//go:build !unit && !integration

package ocppmanager_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/ocppmanager"
)

const (
	stationID = "CP01"
	oneTag    = "TAG1"

	accepted     = "Accepted"
	blocked      = "Blocked"
	resetAction  = "Reset"
	unlockAction = "UnlockConnector"
	softReset    = `{"type":"Soft"}`
	oneConnector = `{"connectorId":1}`
	newLine      = "\n"
	noBody       = " null"
	noFields     = "{}"
	noRows       = "[]"
	space        = " "

	// The requests, as method, path and body.
	listChargers   = "GET /api/charger"
	listTags       = "GET /api/rfid-tag"
	listAllowed    = "GET /api/charge-authorization"
	listConnectors = "GET /api/connector/charger/7"
	addCharger     = "POST /api/charger"
	addTag         = "POST /api/rfid-tag"
	addAllowed     = "POST /api/charge-authorization"
	change         = "PATCH /api/charger/7"
	sendReset      = "POST /api/charger/7/reset"
	sendUnlock     = "POST /api/connector/70/unlock-connector"
	dropAllowed    = "DELETE /api/charge-authorization/90"

	addedCharger = addCharger +
		` {"friendlyName":"CP01","shortcode":"cp01"}`
	addedTag       = addTag + ` {"friendlyName":"TAG1","rfidTag":"TAG1"}`
	acceptedChange = change +
		` {"friendlyName":"CP01","shortcode":"cp01","status":"Accepted"}`
	allowed = addAllowed +
		` {"expiryDate":null,"chargerId":7,"rfidTagId":80}`

	oneCharger = `{"id":7,"friendlyName":"CP01","shortcode":"cp01"}`
	tagRow     = `{"id":80,"rfidTag":"TAG1"}`

	wrongError = "%s: %v, want %v"
	wrongCalls = "%s:\n got %s\nwant %s"

	none     = 0
	profile1 = 1
	once     = 1
	interval = 60
	// lateAnswer is later than the adapter waits for a command.
	lateAnswer = 2500 * time.Millisecond
	// afterwards is the time to log the late answer.
	afterwards = 700 * time.Millisecond
)

// fakeManager answers each request with the data for its method and path. One
// without data gets the status 500, as OCPP Manager answers most errors.
type fakeManager struct {
	data  map[string]string
	calls []string
	delay time.Duration
	mu    sync.Mutex
}

func (f *fakeManager) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	route := req.Method + space + req.URL.Path

	f.mu.Lock()
	f.calls = append(f.calls, strings.TrimSuffix(
		route+" "+string(body), noBody))
	data, found := f.data[route]
	f.mu.Unlock()

	if strings.HasSuffix(route, "/reset") {
		time.Sleep(f.delay)
	}

	if !found {
		writer.WriteHeader(http.StatusInternalServerError)
	}

	_, _ = io.WriteString(writer, `{"message":"","data":`+data+`}`)
}

// manager returns a fake with one charger, one id token and one connector.
func manager() *fakeManager {
	return &fakeManager{
		data: map[string]string{
			listChargers:   "[" + oneCharger + "]",
			listTags:       "[" + tagRow + "]",
			listAllowed:    noRows,
			listConnectors: `[{"id":70,"connectorId":1}]`,
			addCharger:     oneCharger,
			addTag:         tagRow,
			addAllowed:     noFields,
			change:         noFields,
			sendReset:      noFields,
			sendUnlock:     noFields,
			dropAllowed:    noFields,
		},
		calls: nil, delay: none, mu: sync.Mutex{},
	}
}

// start returns a Target for the fake.
func start(t *testing.T, fake http.Handler) *ocppmanager.Target {
	t.Helper()

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := ocppmanager.New(ocppmanager.Config{
		HTTPClient: server.Client(), URL: server.URL + "/",
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// checkCalls compares the requests that the fake got.
func checkCalls(t *testing.T, name string, fake *fakeManager, want ...string) {
	t.Helper()

	fake.mu.Lock()
	defer fake.mu.Unlock()

	if !slices.Equal(fake.calls, want) {
		t.Errorf(wrongCalls, name, strings.Join(fake.calls, newLine),
			strings.Join(want, newLine))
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

	logger := slog.New(slog.DiscardHandler)

	for name, cfg := range map[string]ocppmanager.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, URL: "manager:3000",
			Logger: logger,
		},
		"no logger": {
			HTTPClient: http.DefaultClient, URL: "http://manager:3000",
			Logger: nil,
		},
	} {
		_, err := ocppmanager.New(cfg)
		checkError(t, name, err, ocppmanager.ErrConfig)
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	known, unknown, broken := manager(), manager(), manager()
	unknown.data[listChargers] = noRows
	delete(broken.data, listChargers)

	for name, test := range map[string]struct {
		want  error
		fake  *fakeManager
		calls []string
	}{
		"known":   {nil, known, []string{listChargers, acceptedChange}},
		"unknown": {nil, unknown, []string{listChargers, addedCharger}},
		"broken": {
			control.ErrCSMSRefused, broken, []string{listChargers},
		},
	} {
		err := start(t, test.fake).RegisterStation(
			t.Context(), stationID, station(control.Version16))
		checkError(t, name, err, test.want)
		checkCalls(t, name, test.fake, test.calls...)
	}
}

func TestTarget_RegisterStation_NotSupported(t *testing.T) {
	t.Parallel()

	secured := station(control.Version16)
	secured.SecurityProfile = profile1

	for name, wanted := range map[string]control.Station{
		"OCPP 2.0.1": station("2.0.1"), "security": secured,
	} {
		fake := manager()

		err := start(t, fake).RegisterStation(t.Context(), stationID, wanted)
		checkError(t, name, err, control.ErrNotSupported)
		checkCalls(t, name, fake)
	}
}

// OCPP Manager authorizes an id token for one charger, so a station that comes
// later needs the authorizations too.
func TestTarget_RegisterStation_AfterIDToken(t *testing.T) {
	t.Parallel()

	fake := manager()
	fake.data[listChargers] = noRows
	target := start(t, fake)

	err := target.ProvisionIDToken(
		t.Context(), oneTag, idToken(accepted, ""))
	checkError(t, "provision", err, nil)

	err = target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "register", err, nil)
	checkCalls(t, "both", fake, listChargers, listTags, listAllowed,
		listChargers, addedCharger, listTags, listAllowed, allowed)
}

func TestTarget_SetBootNotification(t *testing.T) {
	t.Parallel()

	fake := manager()
	target := start(t, fake)
	answer := control.BootNotification{
		Status: ocpp16types.RegistrationStatusPending, Interval: nil,
	}

	err := target.SetBootNotification(t.Context(), stationID, answer)
	checkError(t, "Pending", err, nil)

	err = target.SetBootNotification(t.Context(), "CP02", answer)
	checkError(t, "unknown", err, control.ErrUnknownStation)

	seconds := interval
	answer.Interval = &seconds

	err = target.SetBootNotification(t.Context(), stationID, answer)
	checkError(t, "interval", err, control.ErrNotSupported)

	checkCalls(t, "boot", fake, listChargers,
		strings.Replace(acceptedChange, accepted, "Pending", once),
		listChargers)
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	fresh, again, revoked := manager(), manager(), manager()
	fresh.data[listTags] = noRows
	again.data[listAllowed] = `[{"id":90,"chargerId":7,"rfidTagId":80},` +
		`{"id":91,"chargerId":7,"rfidTagId":81}]`
	revoked.data[listAllowed] = again.data[listAllowed]

	for name, test := range map[string]struct {
		fake  *fakeManager
		token control.IDToken
		calls []string
	}{
		"new": {fresh, idToken(accepted, ""), []string{
			listChargers, listTags, addedTag, listAllowed, allowed,
		}},
		"again": {again, idToken(accepted, ""), []string{
			listChargers, listTags, listAllowed, dropAllowed, allowed,
		}},
		blocked: {revoked, idToken(blocked, ""), []string{
			listTags, listAllowed, dropAllowed,
		}},
	} {
		err := start(t, test.fake).ProvisionIDToken(
			t.Context(), oneTag, test.token)
		checkError(t, name, err, nil)
		checkCalls(t, name, test.fake, test.calls...)
	}
}

func TestTarget_ProvisionIDToken_ExpiryDate(t *testing.T) {
	t.Parallel()

	const date = "2030-01-02T03:04:05Z"

	expiry, err := ocpp16types.NewDateTime(date)
	if err != nil {
		t.Fatal(err)
	}

	fake := manager()
	token := idToken(accepted, "")
	token.ExpiryDate = &expiry

	err = start(t, fake).ProvisionIDToken(t.Context(), oneTag, token)
	checkError(t, date, err, nil)
	checkCalls(t, date, fake, listChargers, listTags, listAllowed,
		strings.Replace(allowed, "null", `"`+date+`"`, once))
}

func TestTarget_ProvisionIDToken_Refused(t *testing.T) {
	t.Parallel()

	for name, token := range map[string]control.IDToken{
		"Expired": idToken("Expired", ""), "group": idToken(accepted, "FAMILY"),
	} {
		fake := manager()

		err := start(t, fake).ProvisionIDToken(t.Context(), oneTag, token)
		checkError(t, name, err, control.ErrNotSupported)
		checkCalls(t, name, fake)
	}

	for _, route := range []string{
		listChargers, listTags, listAllowed, addTag, addAllowed, dropAllowed,
	} {
		fake := manager()
		fake.data[listAllowed] = `[{"id":90,"chargerId":7,"rfidTagId":80}]`

		if route == addTag {
			fake.data[listTags] = noRows
		}

		delete(fake.data, route)

		err := start(t, fake).ProvisionIDToken(
			t.Context(), oneTag, idToken(accepted, ""))
		checkError(t, route, err, control.ErrCSMSRefused)
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		action, payload string
		calls           []string
	}{
		{resetAction, softReset, []string{
			listChargers, sendReset + space + softReset,
		}},
		{unlockAction, oneConnector, []string{
			listChargers, listConnectors, sendUnlock + ` {"type":""}`,
		}},
	} {
		fake := manager()

		err := start(t, fake).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		checkError(t, test.action, err, nil)
		checkCalls(t, test.action, fake, test.calls...)
	}
}

func TestTarget_SendCommand_Refused(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		want                 error
		id, action, payload  string
		missing, description string
	}{
		{
			control.ErrNotSupported, stationID, "ClearCache", `{}`,
			"", "another command",
		},
		{
			control.ErrNotSupported, stationID, resetAction, `{"kind":"Soft"}`,
			"", "another field",
		},
		{
			control.ErrNotSupported, stationID, unlockAction,
			`{"connectorId":2}`, "", "unreported connector",
		},
		{
			control.ErrUnknownStation, "CP02", resetAction, softReset,
			"", "unknown station",
		},
		{
			control.ErrCSMSRefused, stationID, resetAction, softReset,
			sendReset, "not connected",
		},
		{
			control.ErrCSMSRefused, stationID, unlockAction, oneConnector,
			listConnectors, "no connectors",
		},
	} {
		fake := manager()
		delete(fake.data, test.missing)

		err := start(t, fake).SendCommand(t.Context(), test.id,
			test.action, json.RawMessage(test.payload))
		checkError(t, test.description, err, test.want)
	}
}

// OCPP Manager answers after the station has answered, and the station answers
// after the control call has ended.
func TestTarget_SendCommand_LateRefusal(t *testing.T) {
	t.Parallel()

	fake := manager()
	fake.delay = lateAnswer
	delete(fake.data, sendReset)

	err := start(t, fake).SendCommand(t.Context(), stationID,
		resetAction, json.RawMessage(softReset))
	checkError(t, "late", err, nil)
	time.Sleep(afterwards)
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := ocppmanager.New(ocppmanager.Config{
		HTTPClient: http.DefaultClient, URL: "http://127.0.0.1:1",
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}

	err = target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "no CSMS", err, control.ErrCSMSUnavailable)
}

func TestTarget_BadAnswer(t *testing.T) {
	t.Parallel()

	fake := manager()
	fake.data[listChargers] = `"text"`

	err := start(t, fake).RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "text", err, control.ErrCSMSRefused)
}
