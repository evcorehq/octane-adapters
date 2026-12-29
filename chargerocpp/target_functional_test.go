//go:build !unit && !integration

package chargerocpp_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/chargerocpp"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	stationID   = "CP01"
	oneTag      = "TAG1"
	accepted    = "Accepted"
	resetAction = "Reset"
	softReset   = `{"type":"Soft"}`
	blocked     = "Blocked"
	invalid     = "Invalid"
	done        = "{}"
	noCards     = "[]"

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
) *chargerocpp.Target {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	target, err := chargerocpp.New(chargerocpp.Config{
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
		Status: status, ExpiryDate: nil, Type: "", GroupID: group,
		Account: nil,
	}
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	outcome := func(_, _ string, _ error) {}

	for name, cfg := range map[string]chargerocpp.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, CommandDone: outcome,
			URL: "charger-ocpp:9100",
		},
		"no client": {
			HTTPClient: nil, CommandDone: outcome,
			URL: "http://charger-ocpp:9100",
		},
	} {
		_, err := chargerocpp.New(cfg)
		checkError(t, name, err, chargerocpp.ErrConfig)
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

// record answers each request with answers, in order, and gives the requests to
// the returned channel.
func record(answers ...string) (http.HandlerFunc, chan string) {
	calls := make(chan string, len(answers))
	left := make(chan string, len(answers))

	for _, one := range answers {
		left <- one
	}

	return func(writer http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		calls <- req.Method + " " + req.URL.Path + " " + string(body)

		_, _ = io.WriteString(writer, <-left)
	}, calls
}

func checkCalls(t *testing.T, name string, calls chan string, want []string) {
	t.Helper()
	close(calls)

	got := slices.Collect(func(yield func(string) bool) {
		for call := range calls {
			if !yield(call) {
				return
			}
		}
	})
	if !slices.Equal(got, want) {
		t.Errorf("%s: requests = %q, want %q", name, got, want)
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	const (
		list    = "GET /api/rfids null"
		add     = `POST /api/rfid-upload {"rfids":[{"id_tag":"TAG1"}]}`
		others  = `[{"id":1,"id_tag":"TAG2","blocked":0}]`
		free    = `[{"id":7,"id_tag":"TAG1","blocked":0}]`
		stopped = `[{"id":7,"id_tag":"TAG1","blocked":1}]`
	)

	for name, test := range map[string]struct {
		status  string
		answers []string
		want    []string
	}{
		"new, accepted": {
			accepted, []string{others, done, free}, []string{list, add, list},
		},
		"new, blocked": {
			blocked,
			[]string{others, done, free, done},
			[]string{list, add, list, `PUT /api/rfid/7 {"blocked":true}`},
		},
		"no longer blocked": {
			accepted,
			[]string{stopped, done},
			[]string{list, `PUT /api/rfid/7 {"blocked":false}`},
		},
		"already accepted": {accepted, []string{free}, []string{list}},
		"no longer known": {
			invalid,
			[]string{free, done},
			[]string{list, "DELETE /api/rfid/7 null"},
		},
		"never known": {invalid, []string{others}, []string{list}},
	} {
		handler, calls := record(test.answers...)
		target := newTarget(t, handler, noCommand(t))

		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(test.status, ""))
		checkError(t, name, err, nil)
		checkCalls(t, name, calls, test.want)
	}
}

func TestTarget_ProvisionIDToken_Error(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want    error
		handler http.HandlerFunc
		token   control.IDToken
	}{
		"Expired": {
			control.ErrNotSupported, answer(http.StatusOK, noCards),
			idToken("Expired", ""),
		},
		"group": {
			control.ErrNotSupported, answer(http.StatusOK, noCards),
			idToken(accepted, "FAMILY"),
		},
		"not stored": {
			control.ErrCSMSRefused, answer(http.StatusOK, noCards),
			idToken(accepted, ""),
		},
		"no JSON": {
			control.ErrCSMSRefused, answer(http.StatusOK, "<html>"),
			idToken(accepted, ""),
		},
		"server error": {
			control.ErrCSMSRefused,
			answer(http.StatusInternalServerError, ""), idToken(accepted, ""),
		},
	} {
		target := newTarget(t, test.handler, noCommand(t))

		err := target.ProvisionIDToken(t.Context(), oneTag, test.token)
		checkError(t, name, err, test.want)
	}
}

func TestTarget_ProvisionIDToken_ChangeRefused(t *testing.T) {
	t.Parallel()

	target := newTarget(t,
		func(writer http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet {
				writer.WriteHeader(http.StatusInternalServerError)

				return
			}

			_, _ = io.WriteString(writer,
				`[{"id":7,"id_tag":"TAG1","blocked":0}]`)
		}, noCommand(t))

	for tag, status := range map[string]string{
		oneTag: blocked, "TAG2": accepted,
	} {
		err := target.ProvisionIDToken(t.Context(), tag, idToken(status, ""))
		checkError(t, tag, err, control.ErrCSMSRefused)
	}

	err := target.ProvisionIDToken(t.Context(), oneTag, idToken(invalid, ""))
	checkError(t, invalid, err, control.ErrCSMSRefused)
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for action, test := range map[string]struct{ payload, want string }{
		"ChangeAvailability": {
			`{"connectorId":0,"type":"Inoperative"}`,
			`change-availability {"connector_id":0,"type":"Inoperative"}`,
		},
		"ChangeConfiguration": {
			`{"key":"HeartbeatInterval","value":"60"}`,
			`change-configuration {"key":"HeartbeatInterval","value":"60"}`,
		},
		"ClearCache": {`{}`, `clear-cache {}`},
		"GetConfiguration": {
			`{"key":["A"]}`, `get-configuration {"keys":["A"]}`,
		},
		"RemoteStartTransaction": {
			`{"connectorId":1,"idTag":"TAG1"}`,
			`remote-start {"connector_id":1,"id_tag":"TAG1"}`,
		},
		"RemoteStopTransaction": {
			`{"transactionId":5}`, `remote-stop {"transaction_id":5}`,
		},
		resetAction: {softReset, `reset {"type":"Soft"}`},
		"TriggerMessage": {
			`{"requestedMessage":"Heartbeat"}`,
			`trigger-message {"requested_message":"Heartbeat"}`,
		},
		"UnlockConnector": {`{"connectorId":1}`, `unlock {"connector_id":1}`},
	} {
		handler, calls := record(done)
		target := newTarget(t, handler, noCommand(t))

		err := target.SendCommand(t.Context(), stationID, action,
			json.RawMessage(test.payload))
		checkError(t, action, err, nil)
		checkCalls(t, action, calls,
			[]string{"POST /api/command/CP01/" + test.want})
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, done), noCommand(t))

	for action, payload := range map[string]string{
		"GetLocalListVersion":    `{}`,
		"RemoteStartTransaction": `{"idTag":"TAG1","chargingProfile":{}}`,
	} {
		err := target.SendCommand(t.Context(), stationID, action,
			json.RawMessage(payload))
		checkError(t, action, err, control.ErrNotSupported)
	}

	err := target.SendCommand(t.Context(), stationID, resetAction, nil)
	if err == nil {
		t.Error("SendCommand without a payload = nil, want an error")
	}
}

func TestTarget_SendCommand_Answer(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want       error
		id, action string
		status     int
	}{
		"no answer": {
			nil, stationID, resetAction, http.StatusGatewayTimeout,
		},
		"CALLERROR": {nil, stationID, resetAction, http.StatusBadGateway},
		"not connected": {
			control.ErrCSMSRefused, stationID, resetAction, http.StatusNotFound,
		},
		"unknown station": {
			control.ErrUnknownStation, "CP02", resetAction, http.StatusOK,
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

// The CSMS answers after the station has answered, which can be later than the
// control call may take.
func TestTarget_SendCommand_Late(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	outcome := make(chan error, oneCall)
	target := newTarget(t,
		func(writer http.ResponseWriter, _ *http.Request) {
			<-release
			writer.WriteHeader(http.StatusNotFound)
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
