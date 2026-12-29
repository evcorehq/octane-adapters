//go:build !unit && !integration

package iobroker_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/iobroker"
)

const (
	stationID = "CP1"
	oneTag    = "TAG1"
	instance  = "ocpp.0"

	accepted    = "Accepted"
	resetAction = "Reset"
	changeKey   = "ChangeConfiguration"
	startAction = "RemoteStartTransaction"
	clearLimits = "ClearChargingProfile"
	available   = "ChangeAvailability"
	softReset   = `{"type":"Soft"}`
	setTrue     = "value=true"
	newLine     = "\n"

	// device is the start of the paths of the states of the station.
	device    = "/get/ocpp.0.%2FCP1"
	connected = device + ".connected"
	button    = device + ".0.softReset"
	setButton = "/set/ocpp.0.%2FCP1.0.softReset?value=true"

	none     = 0
	profile1 = 1
	// shortWait is long enough for a second look at a state.
	shortWait = 400 * time.Millisecond

	wrongError = "%s: %v, want %v"
	wrongCalls = "%s:\n got %s\nwant %s"
)

// fakeBroker answers each request with the state for its path, and with 404
// when it has none. A path in late gets 404 at the first request.
type fakeBroker struct {
	states map[string]string
	late   map[string]bool
	calls  []string
	status int
}

func (f *fakeBroker) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	path := req.URL.RequestURI()
	f.calls = append(f.calls, path)

	answer, found := f.states[path]
	if strings.HasPrefix(path, "/set/") {
		writer.WriteHeader(f.status)

		answer, found = "{}", true
	}

	if !found || f.late[path] {
		delete(f.late, path)
		writer.WriteHeader(http.StatusNotFound)
	}

	_, _ = io.WriteString(writer, answer)
}

// broker returns a fake with a connected station and these states of it.
func broker(states ...string) *fakeBroker {
	fake := &fakeBroker{
		states: map[string]string{connected: `{"val":true}`},
		late:   map[string]bool{}, calls: nil, status: http.StatusOK,
	}
	for _, path := range states {
		fake.states[path] = `{"val":null}`
	}

	return fake
}

// start returns a Target for the fake.
func start(t *testing.T, fake http.Handler) *iobroker.Target {
	t.Helper()

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := iobroker.New(iobroker.Config{
		HTTPClient: server.Client(), URL: server.URL + "/",
		Instance: instance, StateWait: shortWait,
	})
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// checkCalls compares the requests that the fake got.
func checkCalls(t *testing.T, name string, fake *fakeBroker, want ...string) {
	t.Helper()

	got := strings.Join(fake.calls, newLine)
	if got != strings.Join(want, newLine) {
		t.Errorf(wrongCalls, name, got, strings.Join(want, newLine))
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

	for name, cfg := range map[string]iobroker.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, URL: "iobroker:8087",
			Instance: instance, StateWait: none,
		},
		"no instance": {
			HTTPClient: http.DefaultClient, URL: "http://iobroker:8087",
			Instance: "", StateWait: none,
		},
	} {
		_, err := iobroker.New(cfg)
		if !errors.Is(err, iobroker.ErrConfig) {
			t.Errorf(wrongError, name, err, iobroker.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	secured := station(control.Version16)
	secured.SecurityProfile = profile1

	for name, test := range map[string]struct {
		want    error
		id      string
		station control.Station
	}{
		"OCPP 1.6":   {nil, stationID, station(control.Version16)},
		"OCPP 2.0.1": {control.ErrNotSupported, stationID, station("2.0.1")},
		"security":   {control.ErrNotSupported, stationID, secured},
		"a dot": {
			control.ErrNotSupported, "CP.1", station(control.Version16),
		},
	} {
		fake := broker()

		err := start(t, fake).RegisterStation(
			t.Context(), test.id, test.station)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}

		checkCalls(t, name, fake)
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want  error
		token control.IDToken
	}{
		accepted:  {nil, idToken(accepted, "")},
		"Invalid": {control.ErrNotSupported, idToken("Invalid", "")},
		"group":   {control.ErrNotSupported, idToken(accepted, "FAMILY")},
	} {
		fake := broker()

		err := start(t, fake).ProvisionIDToken(
			t.Context(), oneTag, test.token)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}

		checkCalls(t, name, fake)
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload, state, query string }{
		{resetAction, softReset, ".0.softReset", setTrue},
		{resetAction, `{"type":"Hard"}`, ".0.hardReset", setTrue},
		{
			available, `{"connectorId":0,"type":"Operative"}`,
			".0.availability", setTrue,
		},
		{
			available, `{"connectorId":2,"type":"Inoperative"}`,
			".2.availability", "value=false",
		},
		{
			changeKey, `{"key":"Interval","value":"060"}`,
			".configuration.Interval", "type=string&value=060",
		},
		{
			startAction, `{"connectorId":1,"idTag":"ioBroker"}`,
			".1.transactionActive", setTrue,
		},
		{clearLimits, `{"connectorId":1}`, ".1.chargeLimit", "value=0"},
	} {
		fake := broker(device + test.state)

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if err != nil {
			t.Errorf(wrongError, test.payload, err, nil)
		}

		checkCalls(t, test.payload, fake, connected, device+test.state,
			"/set/ocpp.0.%2FCP1"+test.state+"?"+test.query)
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload string }{
		{"ClearCache", `{}`},
		{resetAction, `[]`},
		{resetAction, `{"type":"Other"}`},
		{startAction, `{"connectorId":1,"idTag":"TAG1"}`},
		{startAction, `{"idTag":"ioBroker"}`},
		{clearLimits, `{"connectorId":1,"stackLevel":0}`},
		{changeKey, `{"key":"a.b","value":"1"}`},
	} {
		fake := broker()

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, test.payload, err, control.ErrNotSupported)
		}

		checkCalls(t, test.payload, fake)
	}
}

func TestTarget_SendCommand_WaitsForState(t *testing.T) {
	t.Parallel()

	fake := broker(button)
	fake.late[button] = true

	err := start(t, fake).SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if err != nil {
		t.Fatal(err)
	}

	checkCalls(t, "late state", fake, connected, button, button, setButton)
}

func TestTarget_SendCommand_Errors(t *testing.T) {
	t.Parallel()

	offline, broken := broker(), broker()
	offline.states[connected] = `{"val":false}`
	broken.states[connected] = "<html>"

	nobody, refusing := broker(), broker(button)
	delete(nobody.states, connected)

	refusing.status = http.StatusForbidden

	for name, test := range map[string]struct {
		want error
		fake *fakeBroker
	}{
		"not connected":   {control.ErrCSMSRefused, offline},
		"no JSON":         {control.ErrCSMSRefused, broken},
		"no state":        {control.ErrNotSupported, broker()},
		"unknown station": {control.ErrUnknownStation, nobody},
		"refused":         {control.ErrCSMSRefused, refusing},
	} {
		err := start(t, test.fake).SendCommand(t.Context(), stationID,
			resetAction, json.RawMessage(softReset))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

// ioBroker.ocpp has an option that removes the slash from the states.
func TestTarget_SendCommand_NoSlash(t *testing.T) {
	t.Parallel()

	const bare = "/get/ocpp.0.CP1"

	fake := broker(bare + ".0.softReset")
	delete(fake.states, connected)

	fake.states[bare+".connected"] = `{"val":true}`

	err := start(t, fake).SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if err != nil {
		t.Fatal(err)
	}
}

// A registered station is not unknown, also before it connects.
func TestTarget_SendCommand_Registered(t *testing.T) {
	t.Parallel()

	fake := broker()
	delete(fake.states, connected)

	target := start(t, fake)

	err := target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf(wrongError, "registered", err, control.ErrCSMSRefused)
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := iobroker.New(iobroker.Config{
		HTTPClient: http.DefaultClient, URL: "http://127.0.0.1:1",
		Instance: instance, StateWait: none,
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
