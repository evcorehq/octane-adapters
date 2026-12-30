//go:build !unit && !integration

package ocppcs_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/ocppcs"
)

const (
	stationID   = "CP& 1"
	accepted    = "Accepted"
	resetAction = "Reset"
	unlock      = "UnlockConnector"
	empty       = "{}"
	space       = " "
	softReset   = `{"type":"Soft"}`
	fromStation = `{"status":"Accepted"}`

	none           = 0
	profile1       = 1
	oneResult      = 1
	waitForCommand = 10 * time.Second

	wrongError = "%s: %v, want %v"
)

// newTarget returns a Target for a CSMS that answers with handler.
func newTarget(
	t *testing.T,
	handler http.HandlerFunc,
	done func(station, action string, err error),
) *ocppcs.Target {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	target, err := ocppcs.New(ocppcs.Config{
		HTTPClient: server.Client(), CommandDone: done, URL: server.URL + "/",
	})
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// answer returns a handler with one answer.
func answer(status int, body string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	}
}

// noCommand fails the test for a command that outlived its call.
func noCommand(t *testing.T) func(string, string, error) {
	t.Helper()

	return func(_, _ string, err error) {
		t.Errorf("a command outlived its call: %v", err)
	}
}

func station(version string) control.Station {
	return control.Station{
		OCPPVersion: version, SecurityProfile: none, BasicAuthPassword: nil,
		SerialNumber: "", OrganizationName: "",
	}
}

func idToken(status string) control.IDToken {
	return control.IDToken{
		OCPPVersion: control.Version16,
		Status:      status,
		ExpiryDate:  nil,
		Type:        "",
		GroupID:     "",
		GroupType:   "",
		Account:     nil,
	}
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	done := func(_, _ string, _ error) {}

	for name, cfg := range map[string]ocppcs.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, CommandDone: done,
			URL: "ocpp-cs:9220",
		},
		"no client": {
			HTTPClient: nil, CommandDone: done, URL: "http://ocpp-cs:9220",
		},
	} {
		_, err := ocppcs.New(cfg)
		if !errors.Is(err, ocppcs.ErrConfig) {
			t.Errorf(wrongError, name, err, ocppcs.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	password := "secret"
	secured, named := station(control.Version16), station(control.Version16)
	secured.SecurityProfile = profile1
	secured.BasicAuthPassword = &password
	named.SerialNumber = "1"

	for name, test := range map[string]struct {
		want    error
		id      string
		station control.Station
	}{
		"OCPP 1.6":   {nil, stationID, station(control.Version16)},
		"OCPP 2.0.1": {nil, stationID, station(control.Version201)},
		"OCPP 2.1": {
			control.ErrNotSupported, stationID, station(control.Version21),
		},
		"password":    {control.ErrNotSupported, stationID, secured},
		"certificate": {control.ErrNotSupported, stationID, named},
		"slash": {
			control.ErrNotSupported, "CP/1", station(control.Version16),
		},
	} {
		err := target.RegisterStation(t.Context(), test.id, test.station)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	date, err := ocpp16types.NewDateTime("2099-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	dated, grouped := idToken(accepted), idToken(accepted)
	dated.ExpiryDate = &date
	grouped.GroupID = "FAMILY"
	newer := idToken(accepted)
	newer.OCPPVersion, newer.Type = control.Version21, "ISO14443"
	account := idToken(accepted)
	account.Account = json.RawMessage(empty)

	for name, test := range map[string]struct {
		want  error
		token control.IDToken
	}{
		accepted:  {nil, idToken(accepted)},
		"Blocked": {control.ErrNotSupported, idToken("Blocked")},
		"date":    {control.ErrNotSupported, dated},
		"group":   {control.ErrNotSupported, grouped},
		"account": {control.ErrNotSupported, account},
		"2.1":     {control.ErrNotSupported, newer},
	} {
		err = target.ProvisionIDToken(t.Context(), "AABBCC", test.token)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	var got string

	target := newTarget(t, func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		got = strings.Join([]string{
			req.Method, req.URL.EscapedPath(), string(body),
		}, space)
		_, _ = io.WriteString(w, fromStation)
	}, noCommand(t))

	for _, test := range []struct{ action, payload string }{
		{resetAction, softReset},
		{unlock, `{"connectorId":2}`},
		{unlock, `{"evseId":2,"connectorId":1}`},
	} {
		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		want := "POST /api/v1/ChargePoint/CP&%201/" + test.action + space +
			test.payload

		if err != nil || got != want {
			t.Errorf("%v, got %q, want %q", err, got, want)
		}
	}
}

func TestTarget_SendCommand_Errors(t *testing.T) {
	t.Parallel()

	const notFound = `{"error":{"code":404,"message":"not found"}}`

	for name, test := range map[string]struct {
		want            error
		station, action string
		payload, body   string
		status          int
	}{
		"other connector": {
			control.ErrNotSupported, stationID, unlock,
			`{"evseId":1,"connectorId":2}`, "", http.StatusOK,
		},
		"connector as text": {
			control.ErrNotSupported, stationID, unlock,
			`{"connectorId":"1"}`, "", http.StatusOK,
		},
		"unknown action": {
			control.ErrNotSupported, stationID, "GetLog", empty,
			`{"error":{"code":400,"message":"Unknown operation: 'GetLog'"}}`,
			http.StatusBadRequest,
		},
		"payload that breaks the schema": {
			control.ErrCSMSRefused, stationID, resetAction, empty,
			`{"error":{"code":400,"message":"type is required"}}`,
			http.StatusBadRequest,
		},
		"registered, not connected yet": {
			control.ErrCSMSRefused, stationID, resetAction, softReset,
			notFound, http.StatusNotFound,
		},
		"unknown station": {
			control.ErrUnknownStation, "CP02", resetAction, softReset,
			notFound, http.StatusNotFound,
		},
		"not connected any more": {
			control.ErrCSMSRefused, stationID, resetAction, softReset,
			"no JSON", http.StatusServiceUnavailable,
		},
		"CALLERROR of the station": {
			nil, stationID, resetAction, softReset, `{"error":true}`,
			http.StatusOK,
		},
	} {
		target := newTarget(t, answer(test.status, test.body), noCommand(t))

		err := target.RegisterStation(
			t.Context(), stationID, station(control.Version16))
		if err != nil {
			t.Fatal(err)
		}

		err = target.SendCommand(t.Context(), test.station, test.action,
			json.RawMessage(test.payload))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_SendCommand_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := ocppcs.New(ocppcs.Config{
		HTTPClient: http.DefaultClient, CommandDone: noCommand(t),
		URL: "http://127.0.0.1:1",
	})
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf(wrongError, "no answer", err, control.ErrCSMSUnavailable)
	}
}

// A station answers only after the control call has ended.
func TestTarget_SendCommand_Background(t *testing.T) {
	t.Parallel()

	hold := make(chan struct{})
	done := make(chan error, oneResult)

	target := newTarget(t, func(w http.ResponseWriter, _ *http.Request) {
		<-hold

		_, _ = strings.NewReader(fromStation).WriteTo(w)
	}, func(_, _ string, err error) { done <- err })

	err := target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if err != nil {
		t.Fatal(err)
	}

	close(hold)

	select {
	case err = <-done:
		if err != nil {
			t.Errorf("command = %v, want nil", err)
		}
	case <-time.After(waitForCommand):
		t.Error("the command did not finish")
	}
}
