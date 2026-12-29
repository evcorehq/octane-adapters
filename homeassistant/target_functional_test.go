//go:build !unit && !integration

package homeassistant_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/homeassistant"
)

const (
	stationID = "CP-1"
	oneTag    = "TAG1"
	token     = "secret"

	accepted    = "Accepted"
	resetAction = "Reset"
	startAction = "RemoteStartTransaction"
	stopAction  = "RemoteStopTransaction"
	available   = "ChangeAvailability"
	unlock      = "UnlockConnector"
	getKeys     = "GetConfiguration"
	noFields    = "{}"
	schedule    = "GetCompositeSchedule"
	hardReset   = `{"type":"Hard"}`
	stopOne     = `{"transactionId":7}`
	unlockOne   = `{"connectorId":1}`

	button       = "button.cp_1_reset"
	unlockFlat   = "button.cp_1_unlock"
	unlockFirst  = "button.cp_1_connector_1_unlock"
	stationOn    = "switch.cp_1_availability"
	connectorOn  = "switch.cp_1_connector_2_connnector_availability"
	charge       = "switch.cp_1_connector_2_charge_control"
	transaction  = "sensor.cp_1_connector_2_transaction_id"
	otherStation = "sensor.cp_10_transaction_id"

	unknown     = "unknown"
	unavailable = "unavailable"
	seven       = "7"

	none     = 0
	profile1 = 1
	// shortWait is long enough for a second look at a state.
	shortWait = 400 * time.Millisecond
	// slowAnswer is longer than SendCommand waits.
	slowAnswer = 700 * time.Millisecond
	pollLog    = 20 * time.Millisecond
	tooLate    = 5 * time.Second

	wrongError = "%s: %v, want %v"
	wrongCall  = "%s:\n got %s\nwant %s"
)

// fakeHome is a Home Assistant with these states. It keeps the last service
// that it ran.
type fakeHome struct {
	states map[string]string
	// late has the entities that change their state after the first request.
	late   map[string]string
	call   string
	delay  time.Duration
	status int
	mu     sync.Mutex
}

func (f *fakeHome) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if req.Header.Get("Authorization") != "Bearer "+token {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	if req.Method == http.MethodPost {
		f.run(writer, req)

		return
	}

	name := strings.TrimPrefix(req.URL.Path, "/api/states")
	if name == "" {
		f.list(writer)

		return
	}

	name = strings.TrimPrefix(name, "/")

	state, found := f.states[name]
	if !found {
		writer.WriteHeader(http.StatusNotFound)

		return
	}

	reply(writer, entity(name, state))

	f.change()
}

// run keeps the service, and answers it.
func (f *fakeHome) run(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	f.call = strings.TrimPrefix(req.URL.RequestURI(), "/api/services/") +
		" " + string(body)

	time.Sleep(f.delay)
	writer.WriteHeader(f.status)
	_, _ = io.WriteString(writer, "[]")
}

// list answers with all states.
func (f *fakeHome) list(writer http.ResponseWriter) {
	all := make([]map[string]string, none, len(f.states))
	for id, state := range f.states {
		all = append(all, entity(id, state))
	}

	reply(writer, all)

	f.change()
}

// change gives the late entities their state.
func (f *fakeHome) change() {
	maps.Copy(f.states, f.late)
}

// reply writes an answer as JSON.
func reply(writer io.Writer, answer any) {
	text, err := json.Marshal(answer)
	if err == nil {
		_, _ = writer.Write(text)
	}
}

func entity(id, state string) map[string]string {
	return map[string]string{"entity_id": id, "state": state}
}

// home returns a fake with a connected station and these entities of it.
func home(entities ...string) *fakeHome {
	fake := &fakeHome{
		states: map[string]string{button: unknown}, late: nil,
		call: "", delay: none, status: http.StatusOK, mu: sync.Mutex{},
	}
	for _, id := range entities {
		fake.states[id] = unknown
	}

	return fake
}

// config returns the settings for a server.
func config(client *http.Client, address string) homeassistant.Config {
	return homeassistant.Config{
		HTTPClient: client, Logger: slog.New(slog.DiscardHandler),
		URL: address, Token: token, StateWait: shortWait,
	}
}

// start returns a Target for the fake.
func start(t *testing.T, fake http.Handler) *homeassistant.Target {
	t.Helper()

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := homeassistant.New(config(server.Client(), server.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}

	return target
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

	noToken := config(http.DefaultClient, "http://homeassistant:8123")
	noToken.Token = ""
	noWait := config(http.DefaultClient, "http://homeassistant:8123")
	noWait.StateWait = none

	for name, cfg := range map[string]homeassistant.Config{
		"no scheme": config(http.DefaultClient, "homeassistant:8123"),
		"no token":  noToken,
		"no wait":   noWait,
	} {
		_, err := homeassistant.New(cfg)
		if !errors.Is(err, homeassistant.ErrConfig) {
			t.Errorf(wrongError, name, err, homeassistant.ErrConfig)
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
		"OCPP 2.0.1": {nil, stationID, station("2.0.1")},
		"security":   {control.ErrNotSupported, stationID, secured},
		"a new station": {
			control.ErrNotSupported, "CP2", station(control.Version16),
		},
		"a dot": {
			control.ErrNotSupported, "CP.1", station(control.Version16),
		},
	} {
		err := start(t, home()).RegisterStation(
			t.Context(), test.id, test.station)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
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
		err := start(t, home()).ProvisionIDToken(
			t.Context(), oneTag, test.token)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_SendCommand_Entity(t *testing.T) {
	t.Parallel()

	const press = "button/press"

	for _, test := range []struct{ action, payload, entity, service string }{
		{resetAction, hardReset, button, press},
		{resetAction, `{"type":"\u0048ard"}`, button, press},
		{unlock, unlockOne, unlockFirst, press},
		{unlock, unlockOne, unlockFlat, press},
		{
			available, `{"connectorId":0,"type":"Operative"}`,
			stationOn, "switch/turn_on",
		},
		{
			available, `{"connectorId":2,"type":"Inoperative"}`,
			connectorOn, "switch/turn_off",
		},
	} {
		fake := home(test.entity)

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if err != nil {
			t.Errorf(wrongError, test.payload, err, nil)
		}

		want := test.service + ` {"entity_id":"` + test.entity + `"}`
		if fake.call != want {
			t.Errorf(wrongCall, test.payload, fake.call, want)
		}
	}
}

func TestTarget_SendCommand_Action(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload, call string }{
		{
			getKeys, noFields,
			`get_configuration?return_response {"devid":"CP-1"}`,
		},
		{
			getKeys, `{"key":[]}`,
			`get_configuration?return_response {"devid":"CP-1"}`,
		},
		{
			getKeys, `{"key":["Interval"]}`,
			`get_configuration?return_response ` +
				`{"devid":"CP-1","ocpp_key":"Interval"}`,
		},
		{
			"ClearChargingProfile", noFields,
			`clear_profile {"devid":"CP-1"}`,
		},
		{
			"DataTransfer", `{"vendorId":"V","messageId":"M","data":"D"}`,
			`data_transfer {"data":"D","devid":"CP-1",` +
				`"message_id":"M","vendor_id":"V"}`,
		},
		{
			schedule, `{"connectorId":1,"duration":300}`,
			`get_composite_schedule?return_response ` +
				`{"conn_id":1,"devid":"CP-1","duration":300}`,
		},
		{
			startAction, `{"connectorId":1,"idTag":"060"}`,
			`start_transaction {"conn_id":1,"devid":"CP-1","id_tag":"060"}`,
		},
		{
			"SetChargingProfile",
			`{"connectorId":1,"csChargingProfiles":{"stackLevel":0}}`,
			`set_charge_rate {"conn_id":1,` +
				`"custom_profile":{"stackLevel":0},"devid":"CP-1"}`,
		},
		{
			"TriggerMessage", `{"requestedMessage":"Heartbeat"}`,
			`trigger_custom_message ` +
				`{"devid":"CP-1","requested_message":"Heartbeat"}`,
		},
	} {
		fake := home()

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if err != nil {
			t.Errorf(wrongError, test.payload, err, nil)
		}

		if fake.call != "ocpp/"+test.call {
			t.Errorf(wrongCall, test.payload, fake.call, "ocpp/"+test.call)
		}
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload string }{
		{"ClearCache", noFields},
		{"ChangeConfiguration", `{"key":"Interval","value":"60"}`},
		{getKeys, `{"key":["A","B"]}`},
		{resetAction, `[]`},
		{resetAction, `{"type":"Soft"}`},
		{startAction, `{"idTag":"TAG1"}`},
		{startAction, `{"connectorId":1,"idTag":"T","chargingProfile":{}}`},
		{unlock, `{"connectorId":5}`},
		{available, `{"connectorId":0,"type":"Other"}`},
	} {
		fake := home()

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, test.payload, err, control.ErrNotSupported)
		}

		if fake.call != "" {
			t.Errorf(wrongCall, test.payload, fake.call, "no call")
		}
	}
}

// Home Assistant stops a transaction by its connector.
func TestTarget_SendCommand_Stop(t *testing.T) {
	t.Parallel()

	fake := home(charge, transaction)
	fake.states[otherStation] = seven
	fake.late = map[string]string{transaction: seven}

	err := start(t, fake).SendCommand(t.Context(), stationID, stopAction,
		json.RawMessage(stopOne))
	if err != nil {
		t.Fatal(err)
	}

	want := `switch/turn_off {"entity_id":"` + charge + `"}`
	if fake.call != want {
		t.Errorf(wrongCall, stopAction, fake.call, want)
	}
}

func TestTarget_SendCommand_WaitsForStation(t *testing.T) {
	t.Parallel()

	fake := home()
	fake.states[button] = unavailable
	fake.late = map[string]string{button: unknown}

	err := start(t, fake).SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(hardReset))
	if err != nil {
		t.Fatal(err)
	}
}

// A slow answer about the station must not take longer than StateWait.
func TestTarget_SendCommand_SlowState(t *testing.T) {
	t.Parallel()

	stop := make(chan struct{})
	target := start(t, http.HandlerFunc(
		func(_ http.ResponseWriter, _ *http.Request) { <-stop }))

	t.Cleanup(func() { close(stop) })

	begin := time.Now()

	err := target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(hardReset))
	if !errors.Is(err, control.ErrCSMSUnavailable) ||
		time.Since(begin) > tooLate {
		t.Errorf("after %v: %v, want %v",
			time.Since(begin), err, control.ErrCSMSUnavailable)
	}
}

// A redirect must not take the access token to another address.
func TestTarget_Redirect(t *testing.T) {
	t.Parallel()

	other := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, _ *http.Request) {
			t.Error("the adapter followed the redirect")
		}))
	t.Cleanup(other.Close)

	target := start(t, http.RedirectHandler(other.URL, http.StatusFound))

	err := target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf(wrongError, "redirect", err, control.ErrCSMSRefused)
	}
}

func TestTarget_SendCommand_Errors(t *testing.T) {
	t.Parallel()

	offline, refusing, nobody := home(), home(), home()
	offline.states[button] = unavailable

	// The connector 2 is another station here, "CP-1-connector-2".
	other := home("button.cp_1_connector_2_reset")
	other.states[transaction] = seven
	refusing.status = http.StatusInternalServerError

	delete(nobody.states, button)

	for name, test := range map[string]struct {
		want            error
		fake            *fakeHome
		action, payload string
	}{
		"not connected": {
			control.ErrCSMSRefused, offline, resetAction, hardReset,
		},
		"refused": {
			control.ErrCSMSRefused, refusing, resetAction, hardReset,
		},
		"unknown station": {
			control.ErrUnknownStation, nobody, resetAction, hardReset,
		},
		"no such transaction": {
			control.ErrNotSupported, home(transaction), stopAction, stopOne,
		},
		"transaction of another station": {
			control.ErrNotSupported, other, stopAction, stopOne,
		},
	} {
		err := start(t, test.fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

// safeBuffer is a buffer for a logger of another goroutine.
type safeBuffer struct {
	text bytes.Buffer
	mu   sync.Mutex
}

func (s *safeBuffer) Write(line []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.text.Write(line) //nolint:wrapcheck // never an error
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.text.String()
}

// Home Assistant answers after the station. A late error goes to the log.
func TestTarget_SendCommand_LateError(t *testing.T) {
	t.Parallel()

	fake := home()
	fake.delay, fake.status = slowAnswer, http.StatusInternalServerError

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	logged := new(safeBuffer)
	cfg := config(server.Client(), server.URL)
	cfg.Logger = slog.New(slog.NewTextHandler(logged, nil))

	target, err := homeassistant.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(hardReset))
	if err != nil {
		t.Fatal(err)
	}

	for !strings.Contains(logged.String(), "the command failed") {
		select {
		case <-t.Context().Done():
			t.Fatal("the error is not in the log")
		case <-time.After(pollLog):
		}
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := homeassistant.New(
		config(http.DefaultClient, "http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(hardReset))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf(wrongError, "no answer", err, control.ErrCSMSUnavailable)
	}
}
