//go:build !unit && !integration

package eveys_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/eveys"
)

const (
	stationID    = "CP01"
	otherStation = "CP02"
	oneTag       = "TAG1"
	accepted     = "Accepted"
	resetAction  = "Reset"
	softReset    = `{"type":"Soft"}`
	restToken    = "rest"
	backendToken = "backend"
	registerPath = "/api/eveys/charge-points/register"

	none     = 0
	profile1 = 1
	profile3 = 3
	oneCall  = 1
	interval = 60
	// waitForCommand bounds the wait for the outcome of a command.
	waitForCommand = 10 * time.Second

	wrongError = "%s: %v, want %v"
)

// newTarget returns a Target for a gateway that answers with handler, with one
// registered station. The gateway answers 404 for the password of that one, as
// for each station that has never connected.
func newTarget(
	t *testing.T,
	handler http.HandlerFunc,
	done func(station, action string, err error),
) *eveys.Target {
	t.Helper()

	server := httptest.NewServer(gateway(handler))
	t.Cleanup(server.Close)

	return targetAt(t, server.Client(), server.URL+"/", done)
}

func gateway(handler http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodDelete &&
			strings.Contains(req.URL.Path, stationID) {
			writer.WriteHeader(http.StatusNotFound)

			return
		}

		handler(writer, req)
	}
}

func targetAt(
	t *testing.T,
	client *http.Client,
	address string,
	done func(station, action string, err error),
) *eveys.Target {
	t.Helper()

	target, err := eveys.New(eveys.Config{
		HTTPClient: client, CommandDone: done, URL: address,
		Token: restToken, BackendToken: backendToken,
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

// record answers 200 and gives each request to the returned channel.
func record() (http.HandlerFunc, chan string) {
	calls := make(chan string, oneCall)

	return func(_ http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		calls <- strings.Join([]string{
			req.Header.Get("Authorization"), req.Method, req.URL.Path,
			string(body),
		}, " ")
	}, calls
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	done := func(_, _ string, _ error) {}

	for name, cfg := range map[string]eveys.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, CommandDone: done,
			URL: "eveys:8080", Token: restToken, BackendToken: backendToken,
		},
		"no token": {
			HTTPClient: http.DefaultClient, CommandDone: done,
			URL: "http://eveys:8080", Token: "", BackendToken: backendToken,
		},
	} {
		_, err := eveys.New(cfg)
		checkError(t, name, err, eveys.ErrConfig)
	}
}

func TestTarget_RegisterStation_Password(t *testing.T) {
	t.Parallel()

	handler, calls := record()
	target := newTarget(t, handler, noCommand(t))

	secured := station(control.Version16)
	secured.SecurityProfile = profile1
	password := "6f6374616e65" //nolint:gosec // a test password
	secured.BasicAuthPassword = &password

	err := target.RegisterStation(t.Context(), otherStation, secured)
	checkError(t, "password", err, nil)

	const want = "Bearer rest PUT /api/v1/charge-points/CP02/credentials " +
		`{"password":"octane"}`

	got := <-calls
	if got != want {
		t.Errorf("request = %s, want %s", got, want)
	}
}

func TestTarget_RegisterStation_Error(t *testing.T) {
	t.Parallel()

	text, binary := "6f6374616e65", "ff"

	for name, test := range map[string]struct {
		want     error
		password *string
		version  string
		company  string
		profile  int
		status   int
	}{
		"OCPP 2.0.1": {
			control.ErrNotSupported, nil, control.Version201, "", none,
			http.StatusOK,
		},
		"client certificate": {
			control.ErrNotSupported, nil, control.Version16, "", profile3,
			http.StatusOK,
		},
		"certificate": {
			control.ErrNotSupported, nil, control.Version16, "Octane", none,
			http.StatusOK,
		},
		"binary password": {
			control.ErrNotSupported, &binary, control.Version16, "", profile1,
			http.StatusOK,
		},
		"never connected": {
			control.ErrNotSupported, &text, control.Version16, "", profile1,
			http.StatusNotFound,
		},
		"password refused": {
			control.ErrCSMSRefused, &text, control.Version16, "", profile1,
			http.StatusBadRequest,
		},
		"no answer to the password": {
			control.ErrCSMSRefused, &text, control.Version16, "", profile1,
			http.StatusGatewayTimeout,
		},
		"no password, refused": {
			control.ErrCSMSRefused, nil, control.Version16, "", none,
			http.StatusUnauthorized,
		},
	} {
		target := newTarget(t, answer(test.status, "{}"), noCommand(t))

		err := target.RegisterStation(t.Context(), otherStation,
			control.Station{
				OCPPVersion: test.version, SecurityProfile: test.profile,
				BasicAuthPassword: test.password, SerialNumber: "",
				OrganizationName: test.company,
			})
		checkError(t, name, err, test.want)
	}
}

func TestTarget_SetBootNotification_UnknownStation(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	err := target.SetBootNotification(t.Context(), otherStation,
		control.BootNotification{
			Status: ocpp16types.RegistrationStatusPending, Interval: nil,
		})
	checkError(t, otherStation, err, control.ErrUnknownStation)
}

func TestTarget_ProvisionIDToken_NotSupported(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))
	token := idToken(accepted, "")
	token.OCPPVersion = control.Version201
	token.Type = "ISO14443"

	err := target.ProvisionIDToken(t.Context(), oneTag, token)
	checkError(t, token.Type, err, control.ErrNotSupported)
}

// ask sends a question of the gateway to the backend.
func ask(
	t *testing.T,
	target *eveys.Target,
	path, token, question string,
) (int, string) {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path,
		strings.NewReader(question))
	req.Header.Set("Authorization", "Bearer "+token)

	recorder := httptest.NewRecorder()
	target.Backend().ServeHTTP(recorder, req)

	return recorder.Code, strings.TrimSpace(recorder.Body.String())
}

func TestTarget_Backend_Station(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))
	seconds := interval

	err := target.SetBootNotification(t.Context(), stationID,
		control.BootNotification{
			Status: ocpp16types.RegistrationStatusPending, Interval: &seconds,
		})
	checkError(t, "Pending", err, nil)

	for name, test := range map[string]struct{ question, want string }{
		"admit a new station": {
			`{"cp_id":"CP01","vendor":null}`,
			`{"data":{"cp_id":"CP01","registration_status":"Accepted"},` +
				`"success":true}`,
		},
		"BootNotification": {
			`{"cp_id":"CP01","vendor":"Octane"}`,
			`{"data":{"heartbeat_interval_seconds":60,"cp_id":"CP01",` +
				`"registration_status":"Pending"},"success":true}`,
		},
		"not registered": {
			`{"cp_id":"CP02","vendor":null}`,
			`{"data":{"cp_id":"CP02","registration_status":"Rejected"},` +
				`"success":true}`,
		},
	} {
		_, got := ask(t, target, registerPath, backendToken, test.question)
		if got != test.want {
			t.Errorf("%s: answer = %s, want %s", name, got, test.want)
		}
	}
}

func TestTarget_Backend_IDToken(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	err := target.ProvisionIDToken(
		t.Context(), oneTag, idToken("Expired", "FAMILY"))
	checkError(t, oneTag, err, nil)

	for name, test := range map[string]struct{ path, question, want string }{
		"known": {
			"/api/eveys/sessions/open", `{"id_tag":"TAG1","transaction_id":5}`,
			`{"data":{"id_tag":"TAG1","id_tag_info":{"expiry_date":null,` +
				`"parent_id_tag":"FAMILY","status":"Expired"},` +
				`"transaction_id":5},"success":true}`,
		},
		"unknown": {
			"/api/eveys/authorize", `{"id_tag":"TAG2"}`,
			`{"data":{"id_tag":"TAG2","id_tag_info":{"expiry_date":null,` +
				`"parent_id_tag":"","status":"Invalid"},` +
				`"transaction_id":0},"success":true}`,
		},
	} {
		_, got := ask(t, target, test.path, backendToken, test.question)
		if got != test.want {
			t.Errorf("%s: answer = %s, want %s", name, got, test.want)
		}
	}
}

func TestTarget_Backend_BadRequest(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	for token, want := range map[string]int{
		"wrong": http.StatusUnauthorized, backendToken: http.StatusBadRequest,
	} {
		got, _ := ask(t, target, registerPath, token, "no JSON")
		if got != want {
			t.Errorf("token %s: status = %d, want %d", token, got, want)
		}
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ action, payload, want string }{
		"plain": {resetAction, softReset, `reset {"type":"Soft"}`},
		"connector 0": {
			"ChangeAvailability", `{"connectorId":0,"type":"Inoperative"}`,
			`change-availability {"connector_id":0,"type":"Inoperative"}`,
		},
		"other names": {
			"ClearChargingProfile",
			`{"id":7,"chargingProfilePurpose":"TxProfile"}`,
			`clear-charging-profile ` +
				`{"charging_profile_id":7,"purpose":"TxProfile"}`,
		},
		"flat log": {
			"GetLog",
			`{"logType":"SecurityLog","requestId":3,` +
				`"log":{"remoteLocation":"ftp://a/"}}`,
			`get-log {"location":"ftp://a/","log_type":"SecurityLog",` +
				`"request_id":3}`,
		},
		"nested": {
			"SetChargingProfile",
			`{"connectorId":1,"csChargingProfiles":{"stackLevel":0,` +
				`"chargingSchedule":{"chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":6.0}]}}}`,
			`set-charging-profile {"charging_profile":{"charging_schedule":` +
				`{"charging_schedule_period":[{"limit":6.0,` +
				`"start_period":0}]},"stack_level":0},"connector_id":1}`,
		},
	} {
		handler, calls := record()
		target := newTarget(t, handler, noCommand(t))

		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		checkError(t, name, err, nil)

		want := "Bearer rest POST /api/v1/charge-points/CP01/commands/" +
			test.want

		got := <-calls
		if got != want {
			t.Errorf("%s: request = %s, want %s", name, got, want)
		}
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	target := newTarget(t, answer(http.StatusOK, ""), noCommand(t))

	for name, test := range map[string]struct{ action, payload string }{
		"no such command": {"DeleteCertificate", `{}`},
		"no such field": {
			"RemoteStartTransaction", `{"idTag":"A","chargingProfile":{}}`,
		},
		"dropped 0": {
			"TriggerMessage",
			`{"requestedMessage":"StatusNotification","connectorId":0}`,
		},
		"dropped -0": {
			"TriggerMessage",
			`{"requestedMessage":"StatusNotification","connectorId":-0}`,
		},
		"dropped text": {"DataTransfer", `{"vendorId":"a","data":""}`},
	} {
		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		checkError(t, name, err, control.ErrNotSupported)
	}

	err := target.SendCommand(t.Context(), stationID, resetAction, nil)
	if err == nil {
		t.Error("SendCommand without a payload = nil, want an error")
	}
}

func TestTarget_SendCommand_Answer(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want   error
		id     string
		status int
	}{
		"no answer": {nil, stationID, http.StatusGatewayTimeout},
		"not connected": {
			control.ErrCSMSRefused, stationID, http.StatusNotFound,
		},
		"offline": {
			control.ErrCSMSRefused, stationID, http.StatusServiceUnavailable,
		},
		"unknown station": {
			control.ErrUnknownStation, otherStation, http.StatusOK,
		},
	} {
		target := newTarget(t, answer(test.status, "{}"), noCommand(t))

		err := target.SendCommand(t.Context(), test.id, resetAction,
			json.RawMessage(softReset))
		checkError(t, name, err, test.want)
	}
}

// The gateway stores a new password only when the operator gives it.
func TestTarget_SendCommand_Password(t *testing.T) {
	t.Parallel()

	for status, want := range map[string]int{
		"Accepted": oneCall + oneCall, "RebootRequired": oneCall + oneCall,
		"Rejected": oneCall,
	} {
		var got []string

		target := newTarget(t,
			func(writer http.ResponseWriter, req *http.Request) {
				body, _ := io.ReadAll(req.Body)
				got = append(got, fmt.Sprintf("%s %s %s",
					req.Method, req.URL.Path, body))
				_, _ = io.WriteString(writer, `{"status":"`+status+`"}`)
			}, noCommand(t))

		err := target.SendCommand(t.Context(), stationID,
			"ChangeConfiguration", json.RawMessage(
				`{"key":"authorizationkey","value":"6162"}`))
		checkError(t, status, err, nil)

		if len(got) != want {
			t.Fatalf("%s: requests = %q, want %d", status, got, want)
		}

		const stored = `PUT /api/v1/charge-points/CP01/credentials ` +
			`{"password":"ab"}`

		if last := got[len(got)-oneCall]; want > oneCall && last != stored {
			t.Errorf("last request = %s, want %s", last, stored)
		}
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

// The gateway answers after the station has answered, which can be later than
// the control call may take.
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
