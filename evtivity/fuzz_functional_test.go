//go:build !unit && !integration

package evtivity_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/testutil"
)

// FuzzSetVariables sends any payload of SetVariables. A payload that the
// adapter refuses changes no password.
func FuzzSetVariables(f *testing.F) {
	const password = `{"setVariableData":[{"attributeValue":"ab",` +
		`"component":{"name":"SecurityCtrlr"},` +
		`"variable":{"name":"BasicAuthPassword"}`

	for _, seed := range []string{
		password + `}]}`,
		password + `,"attributeType":"Actual"}]}`,
		password + `,"attributeType":"Target"}]}`,
		password + `,"attributeType":42}]}`,
		password + `,"other":1}]}`,
		`{"setVariableData":[{"component":{"name":"A"}}]}`,
		`{"setVariableData":7}`, `{}`, `null`,
	} {
		f.Add(seed)
	}

	f.Fuzz(checkSetVariables)
}

func checkSetVariables(t *testing.T, payload string) {
	if !json.Valid([]byte(payload)) ||
		!strings.HasPrefix(payload, "{") {
		t.Skip("the control contract takes only JSON objects")
	}

	//nolint:gosec // a path
	const setPassword = "POST /v1/stations/sta_1/credentials"

	csms := newFake(map[string]answer{
		listStations: ok(firstStation +
			`"ocppProtocol":"ocpp2.0.1","isOnline":true}]}`),
		setPassword: ok(stored), setVariables21: ok(stored),
	})
	target := targetAt(t, testutil.Client(csms), testutil.CSMSURL)

	err := target.SendCommand(t.Context(), stationID, setVariables,
		json.RawMessage(payload))
	if err == nil {
		return
	}

	var wrongType *json.UnmarshalTypeError
	if !errors.Is(err, control.ErrNotSupported) &&
		!errors.As(err, &wrongType) {
		t.Errorf("error = %v, want ErrNotSupported or a wrong type", err)
	}

	csms.check(t, listStations)
}
