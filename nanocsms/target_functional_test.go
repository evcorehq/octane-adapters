//go:build !unit && !integration

package nanocsms_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/nanocsms"
)

const (
	stationID   = "CP01"
	oneTag      = "TAG1"
	accepted    = "Accepted"
	resetAction = "Reset"
	softReset   = `{"type":"Soft"}`
	sentReset   = `POST /api/call {"identity":"CP01","action":"Reset",` +
		`"payload":{"type":"Soft"}}`

	none     = 0
	profile1 = 1
	oneCall  = 1
	interval = 60
	// waitForCommand bounds the wait for the outcome of a command.
	waitForCommand = 10 * time.Second

	wrongError = "%s: %v, want %v"
)

// newTarget returns a Target for a CSMS that answers with handler, with one
// registered station.
func newTarget(
	t *testing.T,
	handler http.HandlerFunc,
	done func(station, action string, err error),
) *nanocsms.Target {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	target, err := nanocsms.New(nanocsms.Config{
		HTTPClient: server.Client(), CommandDone: done, URL: server.URL + "/",
	})
	if err != nil {
		t.Fatal(err)
	}

	err = target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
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

func checkError(t *testing.T, name string, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Errorf(wrongError, name, err, want)
	}
}

func station(version string) control.Station {
	return control.Station{
		OCPPVersion: version, SecurityProfile: none, BasicAuthPassword: nil,
		SerialNumber: "", OrganizationName: "",
	}
}

func idToken(status, group string) control.IDToken {
	return control.IDToken{
		OCPPVersion: control.Version16,
		Status:      status,
		ExpiryDate:  nil,
		Type:        "",
		GroupID:     group,
		GroupType:   "",
		Account:     nil,
	}
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	done := func(_, _ string, _ error) {}

	for name, cfg := range map[string]nanocsms.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, CommandDone: done,
			URL: "nano-csms:8080",
		},
		"no client": {
			HTTPClient: nil, CommandDone: done, URL: "http://nano-csms:8080",
		},
	} {
		_, err := nanocsms.New(cfg)
		checkError(t, name, err, nanocsms.ErrConfig)
	}
}

func TestTarget_RegisterStation_NotSupported(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))
	secured := station(control.Version16)
	secured.SecurityProfile = profile1

	for name, wanted := range map[string]control.Station{
		"OCPP 2.0.1": station(control.Version201), "security": secured,
	} {
		err := target.RegisterStation(t.Context(), stationID, wanted)
		checkError(t, name, err, control.ErrNotSupported)
	}
}

func TestTarget_SetBootNotification(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))
	seconds := interval

	for name, test := range map[string]struct {
		want     error
		interval *int
		status   ocpp16types.RegistrationStatus
	}{
		accepted: {nil, nil, ocpp16types.RegistrationStatusAccepted},
		"Pending": {
			control.ErrNotSupported, nil,
			ocpp16types.RegistrationStatusPending,
		},
		"interval": {
			control.ErrNotSupported, &seconds,
			ocpp16types.RegistrationStatusAccepted,
		},
	} {
		err := target.SetBootNotification(t.Context(), stationID,
			control.BootNotification{
				Status: test.status, Interval: test.interval,
			})
		checkError(t, name, err, test.want)
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	for name, test := range map[string]struct {
		want  error
		token control.IDToken
	}{
		accepted:  {nil, idToken(accepted, "")},
		"Blocked": {control.ErrNotSupported, idToken("Blocked", "")},
		"group":   {control.ErrNotSupported, idToken(accepted, "FAMILY")},
	} {
		err := target.ProvisionIDToken(t.Context(), oneTag, test.token)
		checkError(t, name, err, test.want)
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	calls := make(chan string, oneCall)
	target := newTarget(t,
		func(writer http.ResponseWriter, req *http.Request) {
			body, _ := io.ReadAll(req.Body)
			calls <- req.Method + " " + req.URL.Path + " " + string(body)

			_, _ = io.WriteString(writer, `{"result":{"status":"Accepted"}}`)
		}, noCommand(t))

	err := target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	checkError(t, resetAction, err, nil)

	got := <-calls
	if got != sentReset {
		t.Errorf("request = %s, want %s", got, sentReset)
	}
}

func TestTarget_SendCommand_Answer(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want       error
		id, action string
		status     int
	}{
		"CALLERROR": {nil, stationID, resetAction, http.StatusBadGateway},
		"not connected": {
			control.ErrCSMSRefused, stationID, resetAction, http.StatusConflict,
		},
		"unknown station": {
			control.ErrUnknownStation, "CP02", resetAction, http.StatusOK,
		},
		"Security Whitepaper": {
			control.ErrNotSupported, stationID, "GetLog", http.StatusOK,
		},
		"OCPP 2.0.1": {
			control.ErrNotSupported, stationID, "SetVariables", http.StatusOK,
		},
	} {
		target := newTarget(t, answer(test.status, "{}"), noCommand(t))

		err := target.SendCommand(t.Context(), test.id, test.action,
			json.RawMessage(softReset))
		checkError(t, name, err, test.want)
	}
}

func TestTarget_SendCommand_Unavailable(t *testing.T) {
	t.Parallel()

	target := newTarget(t,
		func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}, noCommand(t))

	err := target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	checkError(t, "no answer", err, control.ErrCSMSUnavailable)
}

// nano-csms answers after the station has answered, which can be later than the
// control call may take.
func TestTarget_SendCommand_Late(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	outcome := make(chan error, oneCall)
	target := newTarget(t,
		func(writer http.ResponseWriter, _ *http.Request) {
			<-release
			writer.WriteHeader(http.StatusConflict)
		},
		func(_, _ string, err error) { outcome <- err })

	err := target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	checkError(t, "in time", err, nil)
	close(release)

	select {
	case err = <-outcome:
		checkError(t, "late", err, control.ErrCSMSRefused)
	case <-time.After(waitForCommand):
		t.Error("CommandDone was not called")
	}
}
