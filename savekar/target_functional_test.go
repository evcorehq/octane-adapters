//go:build !unit && !integration

package savekar_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/savekar"
)

const (
	stationID = "CP 1"
	oneTag    = "TAG&1"
	email     = "operator@example.com"
	password  = "a password"
	token     = "a token"

	accepted    = "Accepted"
	resetAction = "Reset"
	softReset   = `{"type":"Soft"}`
	newLine     = "\n"
	getAction   = "GetConfiguration"
	startAction = "RemoteStartTransaction"
	logIn       = "log in"
	space       = " "

	postLogin = "POST /api/auth/login"
	login     = postLogin + " " +
		`{"email":"operator@example.com","password":"a password"}`
	getChargers  = "GET /api/chargers"
	postChargers = "POST /api/chargers"
	getSites     = "GET /api/stations"
	postSites    = "POST /api/stations"
	getTags      = "GET /api/rfid"
	postTags     = "POST /api/rfid"
	putTag       = "PUT /api/rfid/9"
	postReset    = "POST /api/ocpp/reset"

	// oneCharger has another charger too.
	oneCharger = `{"data":[{"charger_id":3,"name":"CP 11"},` +
		`{"charger_id":4,"name":"CP 1"}]}`
	oneSite = `{"data":[{"id":6,"station_name":"Octane"}]}`
	// newCharger is the charger that the adapter creates.
	newCharger = `{"charging_station_id":6,"firmware_version":"unknown",` +
		`"manufacturer":"Octane","manufacturing_date":"2020-01-01T00:00:00Z",` +
		`"model":"Octane","name":"CP 1","owner_id":7,"power_capacity":0,` +
		`"power_consumption":0,"serial_number":"CP 1",` +
		`"service_contacts":"unknown","warranty_period":"unknown"}`
	newSite = `{"city":"unknown","emergency_contact":"unknown","latitude":0,` +
		`"longitude":0,"on_site_contact_details":"unknown",` +
		`"on_site_person_name":"unknown","owner_id":7,` +
		`"postal_code":"unknown","state":"unknown","station_name":"Octane",` +
		`"street_name":"unknown"}`

	none     = 0
	profile1 = 1

	wrongError = "%s: %v, want %v"
	wrongCalls = "%s:\n got %s\nwant %s"
)

// reply is one answer of the fake CSMS.
type reply struct {
	body   string
	status int
}

// fakeCSMS answers each request with the reply for its method and path, and
// with 200 when it has none. It keeps the requests with their bodies.
type fakeCSMS struct {
	replies map[string]reply
	calls   []string
}

func (f *fakeCSMS) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	call := req.Method + space + req.URL.Path
	f.calls = append(f.calls, strings.TrimSpace(call+space+string(body)))

	answer, found := f.replies[call]

	switch {
	case found:
	case req.URL.Path == "/api/auth/login":
		answer = reply{status: http.StatusOK, body: `{"data":{"token":"` +
			token + `","user":{"id":7}}}`}
	case req.Header.Get("Authorization") != "Bearer "+token:
		answer = reply{status: http.StatusForbidden, body: ""}
	default:
		answer = reply{status: http.StatusOK, body: "{}"}
	}

	writer.WriteHeader(answer.status)
	_, _ = io.WriteString(writer, answer.body)
}

// start returns a Target for a fake CSMS with these replies.
func start(
	t *testing.T,
	replies map[string]reply,
) (*fakeCSMS, *savekar.Target) {
	t.Helper()

	fake := &fakeCSMS{replies: replies, calls: nil}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := savekar.New(savekar.Config{
		HTTPClient: server.Client(), URL: server.URL + "/",
		Email: email, Password: password,
	})
	if err != nil {
		t.Fatal(err)
	}

	return fake, target
}

// checkCalls compares the requests that the fake got.
func checkCalls(t *testing.T, name string, fake *fakeCSMS, want ...string) {
	t.Helper()

	got := strings.Join(fake.calls, newLine)
	if got != strings.Join(want, newLine) {
		t.Errorf(wrongCalls, name, got, strings.Join(want, newLine))
	}
}

func ok(body string) reply {
	return reply{status: http.StatusOK, body: body}
}

func failed() reply {
	return reply{status: http.StatusInternalServerError, body: "failed"}
}

func station(version string) control.Station {
	return control.Station{
		OCPPVersion: version, SecurityProfile: none, BasicAuthPassword: nil,
		SerialNumber: "", OrganizationName: "",
	}
}

func idToken(status string) control.IDToken {
	return control.IDToken{
		Status: status, ExpiryDate: nil, Type: "", GroupID: "", Account: nil,
	}
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	for name, cfg := range map[string]savekar.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, URL: "savekar:3000",
			Email: email, Password: password,
		},
		"no password": {
			HTTPClient: http.DefaultClient, URL: "http://savekar:3000",
			Email: email, Password: "",
		},
	} {
		_, err := savekar.New(cfg)
		if !errors.Is(err, savekar.ErrConfig) {
			t.Errorf(wrongError, name, err, savekar.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		replies map[string]reply
		calls   []string
	}{
		"known station": {
			map[string]reply{getChargers: ok(oneCharger)},
			[]string{login, getChargers},
		},
		"known site": {
			map[string]reply{getSites: ok(oneSite)},
			[]string{
				login, getChargers, getSites, postChargers + space + newCharger,
			},
		},
		"first station": {
			map[string]reply{postSites: {
				status: http.StatusCreated, body: `{"data":{"id":6}}`,
			}},
			[]string{
				login, getChargers, getSites, postSites + space + newSite,
				postChargers + space + newCharger,
			},
		},
	} {
		fake, target := start(t, test.replies)

		err := target.RegisterStation(
			t.Context(), stationID, station(control.Version16))
		if err != nil {
			t.Errorf(wrongError, name, err, nil)
		}

		checkCalls(t, name, fake, test.calls...)
	}
}

func TestTarget_RegisterStation_NotSupported(t *testing.T) {
	t.Parallel()

	secret := password
	secured := station(control.Version16)
	secured.SecurityProfile = profile1
	secured.BasicAuthPassword = &secret

	for name, test := range map[string]struct {
		id      string
		station control.Station
	}{
		"OCPP 2.0.1": {stationID, station(control.Version201)},
		"password":   {stationID, secured},
		"number":     {"12", station(control.Version16)},
	} {
		fake, target := start(t, nil)

		err := target.RegisterStation(t.Context(), test.id, test.station)
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, name, err, control.ErrNotSupported)
		}

		checkCalls(t, name, fake)
	}
}

func TestTarget_RegisterStation_Refused(t *testing.T) {
	t.Parallel()

	for name, replies := range map[string]map[string]reply{
		logIn:         {postLogin: failed()},
		"no JSON":     {getChargers: ok("<html>")},
		"list":        {getChargers: failed()},
		"sites":       {getSites: failed()},
		"new site":    {postSites: failed()},
		"new station": {getSites: ok(oneSite), postChargers: failed()},
	} {
		_, target := start(t, replies)

		err := target.RegisterStation(
			t.Context(), stationID, station(control.Version16))
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf(wrongError, name, err, control.ErrCSMSRefused)
		}
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	const stored = `{"data":[{"rfid_user_id":8,"rfid_tag":"TAG&11"},` +
		`{"rfid_user_id":9,"rfid_tag":"TAG&1"}]}`

	for status, active := range map[string]string{
		accepted: "true", "Invalid": "false",
	} {
		fake, target := start(t, nil)

		err := target.ProvisionIDToken(t.Context(), oneTag, idToken(status))
		if err != nil {
			t.Errorf(wrongError, status, err, nil)
		}

		checkCalls(t, "new "+status, fake, login, getTags,
			postTags+` {"active":`+active+
				`,"name":"Octane","owner_id":7,"rfid_tag":"TAG\u00261"}`)

		fake, target = start(t, map[string]reply{getTags: ok(stored)})

		err = target.ProvisionIDToken(t.Context(), oneTag, idToken(status))
		if err != nil {
			t.Errorf(wrongError, status, err, nil)
		}

		checkCalls(t, "known "+status, fake, login, getTags,
			putTag+` {"active":`+active+`}`)
	}
}

func TestTarget_ProvisionIDToken_Errors(t *testing.T) {
	t.Parallel()

	date, err := ocpp16types.NewDateTime("2099-01-01T10:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	expiring := idToken(accepted)
	expiring.ExpiryDate = &date

	for name, test := range map[string]struct {
		want    error
		replies map[string]reply
		token   control.IDToken
	}{
		"Blocked":     {control.ErrNotSupported, nil, idToken("Blocked")},
		"expiry date": {control.ErrNotSupported, nil, expiring},
		logIn: {
			control.ErrCSMSRefused,
			map[string]reply{postLogin: failed()},
			idToken(accepted),
		},
		"list": {
			control.ErrCSMSRefused,
			map[string]reply{getTags: failed()},
			idToken(accepted),
		},
		"store": {
			control.ErrCSMSRefused,
			map[string]reply{postTags: failed()},
			idToken(accepted),
		},
	} {
		_, target := start(t, test.replies)

		err := target.ProvisionIDToken(t.Context(), oneTag, test.token)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload, call string }{
		{
			"ChangeConfiguration", `{"key":"K","value":"1"}`,
			`set-configuration {"chargerId":4,` +
				`"configurationKey":[{"key":"K","value":"1"}]}`,
		},
		{
			getAction, `{"key":["K"]}`,
			`get-configuration {"chargerId":4,"key":["K"]}`,
		},
		{getAction, `{}`, `get-configuration {"chargerId":4}`},
		{
			startAction, `{"connectorId":1,"idTag":"T"}`,
			`remote-start {"chargerId":4,"connectorId":1,"idTag":"T"}`,
		},
		{
			"RemoteStopTransaction", `{"transactionId":5}`,
			`remote-stop {"chargerId":4,"transactionId":5}`,
		},
		{resetAction, softReset, `reset {"chargerId":4,"type":"Soft"}`},
		{
			"TriggerMessage", `{"requestedMessage":"Heartbeat"}`,
			`trigger-message {"chargerId":4,"requestedMessage":"Heartbeat"}`,
		},
		{
			"UnlockConnector", `{"connectorId":1}`,
			`unlock {"chargerId":4,"connectorId":1}`,
		},
	} {
		fake, target := start(t, map[string]reply{
			getChargers: ok(oneCharger),
		})

		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		if err != nil {
			t.Errorf(wrongError, test.action, err, nil)
		}

		checkCalls(t, test.action, fake,
			login, getChargers, "POST /api/ocpp/"+test.call)
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload string }{
		{"ClearCache", `{}`},
		{getAction, `null`},
		{resetAction, `[]`},
		{startAction, `{"idTag":"T"}`},
		{
			startAction,
			`{"connectorId":1,"idTag":"T","chargingProfile":{}}`,
		},
	} {
		fake, target := start(t, nil)

		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, test.payload, err, control.ErrNotSupported)
		}

		checkCalls(t, test.payload, fake)
	}
}

func TestTarget_SendCommand_Errors(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want    error
		replies map[string]reply
	}{
		logIn: {
			control.ErrCSMSRefused,
			map[string]reply{postLogin: failed()},
		},
		"unknown station": {control.ErrUnknownStation, nil},
		"refused": {
			control.ErrCSMSRefused,
			map[string]reply{getChargers: ok(oneCharger), postReset: failed()},
		},
		"not connected": {
			control.ErrCSMSRefused,
			map[string]reply{
				getChargers: ok(oneCharger),
				postReset:   ok(`{"success":true,"status":"Rejected"}`),
			},
		},
	} {
		_, target := start(t, test.replies)

		err := target.SendCommand(t.Context(), stationID, resetAction,
			json.RawMessage(softReset))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := savekar.New(savekar.Config{
		HTTPClient: http.DefaultClient, URL: "http://127.0.0.1:1",
		Email: email, Password: password,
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
