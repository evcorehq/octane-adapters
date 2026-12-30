//go:build !unit && !integration

package codetics_test

import (
	"encoding/json"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

// FuzzProfileCommands sends any payload with each command for charging
// profiles. The CSMS gets exactly one request for each.
func FuzzProfileCommands(f *testing.F) {
	for _, seed := range []string{
		set21, setNowhere, update21, noUpdateID, clearCustom, clearMixed,
		`{"connectorId":1,"csChargingProfiles":{"id":7}}`,
		`{"chargingProfileId":7}`, `{"chargingProfileCriteria":{"evseId":1}}`,
		`{"evseId":"1"}`, `{}`, `[]`, `null`,
	} {
		f.Add(seed)
	}

	f.Fuzz(checkProfileCommands)
}

func checkProfileCommands(t *testing.T, payload string) {
	if !json.Valid([]byte(payload)) {
		t.Skip("the control contract takes only JSON")
	}

	csms := new(fakeCSMS)
	target := targetAt(t, testutil.Client(csms), testutil.CSMSURL, nil)
	actions := []string{setAction, clearAction, updateAction}

	for _, action := range actions {
		err := target.SendCommand(t.Context(), stationID, action,
			json.RawMessage(payload))
		if err != nil {
			t.Errorf("%s: %v", action, err)
		}
	}

	if len(csms.requests) != len(actions) {
		t.Errorf("requests %q, want one for each command", csms.requests)
	}
}
