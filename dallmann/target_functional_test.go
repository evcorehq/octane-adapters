//go:build !unit && !integration

package dallmann_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/dallmann"
)

const (
	stationID = "CP& 1"
	oneTag    = "TAG 1"
	apiKey    = "api-key"
	user      = "admin"
	password  = "web-password"
	formToken = "token=1"
	slash     = "/"

	stationsPage = "/Home/ChargePoint/"
	tagsPage     = "/Home/ChargeTag/"
	newRow       = "@"

	accepted = "Accepted"
	blocked  = "Blocked"
	expired  = "Expired"
	invalid  = "Invalid"
	iso14443 = "ISO14443"

	resetAction  = "Reset"
	remoteStart  = "RemoteStartTransaction"
	softReset    = `{"type":"Soft"}`
	getCommand   = "GET /API/"
	postCommand  = "POST /API/"
	stationPath  = "/CP&%201"
	usernameName = "Username"
	passwordName = "Password"
	expiryName   = "ExpiryDate"
	groupField   = "ParentTagId"
	notBlocked   = "false"

	unlock       = "UnlockConnector"
	requestStart = "RequestStartTransaction"
	getConfig    = "GetConfiguration"
	getVariables = "GetVariables"
	setVariables = "SetVariables"
	empty        = "{}"
	customData   = `{"customData":{}}`

	none           = 0
	tooLong        = 51
	day            = 24 * time.Hour
	profile1       = 1
	profile2       = 2
	oneSignIn      = 1
	secondSignIn   = 2
	oneResult      = 1
	manySteps      = 20
	waitForCommand = 10 * time.Second

	wrongError = "%s: %v, want %v"
)

// station is a station of OCPP 1.6. A profile of 0 is none.
func station(profile int, secret *string) control.Station {
	return control.Station{
		OCPPVersion: control.Version16, SecurityProfile: profile,
		BasicAuthPassword: secret, SerialNumber: "", OrganizationName: "",
	}
}

func idToken(status string, expiry *ocpp16types.DateTime) control.IDToken {
	return control.IDToken{
		Status: status, ExpiryDate: expiry, Type: "", GroupID: "",
		Account: nil,
	}
}

func date(t *testing.T, text string) *ocpp16types.DateTime {
	t.Helper()

	value, err := ocpp16types.NewDateTime(text)
	if err != nil {
		t.Fatal(err)
	}

	return &value
}

// fakeCSMS plays the web pages and the server API that the adapter uses.
type fakeCSMS struct {
	// rows holds the form of each station and tag, by the path of its page.
	rows map[string]url.Values
	// commands are the calls of the server API, with their bodies.
	commands []string
	// answer is what the server API answers. Empty: Accepted.
	answer string
	// hold delays the answer of the server API until it is closed.
	hold     chan struct{}
	signIns  int
	signedIn bool
	// expiring ends the session at the next form.
	expiring bool
	status   int
	mu       sync.Mutex
}

func (f *fakeCSMS) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := req.URL.Path

	if f.expiring && f.signedIn && req.Method == http.MethodPost {
		f.expiring, f.signedIn = false, false
	}

	switch {
	case strings.HasPrefix(path, "/API/"):
		f.command(writer, req)
	case path == "/Account/Login":
		f.signIn(writer, req)
	case !f.signedIn:
		http.Redirect(writer, req, "/Account/Login?ReturnUrl=x",
			http.StatusFound)
	case req.Method == http.MethodPost:
		f.store(writer, req)
	default:
		f.show(writer, path)
	}
}

// tokenField is the hidden field as OCPP.Core writes it.
const tokenField = `<input name="__RequestVerificationToken" type="hidden" ` +
	`value="` + formToken + `" />`

func (f *fakeCSMS) signIn(writer http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet {
		_, _ = io.WriteString(writer, tokenField)

		return
	}

	if req.FormValue("__RequestVerificationToken") != formToken ||
		req.FormValue(usernameName) != user ||
		req.FormValue(passwordName) != password {
		_, _ = io.WriteString(writer, `<div class="text-danger `+
			`validation-summary-errors"><ul><li>Invalid login</li></ul></div>`)

		return
	}

	f.signIns++
	f.signedIn = true

	http.Redirect(writer, req, "/", http.StatusFound)
}

// idField is the name of the field with the id on the page.
func idField(path string) string {
	if strings.HasPrefix(path, tagsPage) {
		return "TagId"
	}

	return "ChargePointId"
}

// show answers with the row, with an empty form for a new one, or with the list
// for a row that does not exist.
func (f *fakeCSMS) show(writer http.ResponseWriter, path string) {
	shown := ""

	for stored, fields := range f.rows {
		if strings.EqualFold(stored, path) {
			shown = fields.Get(idField(path))
		}
	}

	if shown == "" && !strings.HasSuffix(path, newRow) {
		_, _ = io.WriteString(writer, "<table></table>")

		return
	}

	_, _ = fmt.Fprintf(writer, `%s<input type="text" name="%s" value="%s">`,
		tokenField, idField(path), html.EscapeString(shown))
}

func (f *fakeCSMS) store(writer http.ResponseWriter, req *http.Request) {
	_ = req.ParseForm()
	fields := req.PostForm
	path := req.URL.Path

	if fields.Get("__RequestVerificationToken") != formToken {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	if fields.Get(groupField) == "refused" {
		_, _ = io.WriteString(writer,
			`<div class="col-sm-12 text-danger">not &amp; valid</div>`)

		return
	}

	if fields.Get(groupField) == "broken" {
		http.Redirect(writer, req, "/Home/Error", http.StatusFound)

		return
	}

	list, row := path[:strings.LastIndex(path, slash)+oneResult], path

	if strings.HasSuffix(path, newRow) {
		row = list + fields.Get(idField(path))
	}

	f.rows[row] = fields

	if fields.Get("action") == "Delete" {
		delete(f.rows, row)
	}

	writer.Header().Set("Location", list)
	writer.WriteHeader(http.StatusFound)
}

func (f *fakeCSMS) command(writer http.ResponseWriter, req *http.Request) {
	if req.Header.Get("X-Api-Key") != apiKey {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	body, _ := io.ReadAll(req.Body)
	f.commands = append(f.commands, strings.TrimSpace(
		req.Method+" "+req.URL.EscapedPath()+" "+string(body)))

	if f.hold != nil {
		f.mu.Unlock()
		<-f.hold
		f.mu.Lock()
	}

	if f.status != none {
		writer.WriteHeader(f.status)
	}

	if f.answer == "" {
		f.answer = `{"status": "Accepted"}`
	}

	_, _ = io.WriteString(writer, f.answer)
}

// start returns a fake OCPP.Core, and the configuration of a Target for it.
func start(t *testing.T) (*fakeCSMS, dallmann.Config) {
	t.Helper()

	fake := &fakeCSMS{
		rows: map[string]url.Values{}, commands: nil, answer: "", hold: nil,
		signIns: none, signedIn: false, expiring: false, status: none,
		mu: sync.Mutex{},
	}

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	return fake, dallmann.Config{
		HTTPClient: server.Client(), ServerURL: server.URL + slash,
		ManagementURL: server.URL + slash, APIKey: apiKey,
		User: user, Password: password,
		CommandDone: func(_, _ string, err error) {
			t.Errorf("a command outlived its call: %v", err)
		},
	}
}

func newTarget(t *testing.T, cfg dallmann.Config) *dallmann.Target {
	t.Helper()

	target, err := dallmann.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// registered returns a Target whose CSMS knows the station.
func registered(t *testing.T) (*fakeCSMS, *dallmann.Target) {
	t.Helper()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	err := target.RegisterStation(t.Context(), stationID, station(none, nil))
	if err != nil {
		t.Fatal(err)
	}

	return fake, target
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	_, cfg := start(t)

	noServer, noManagement, noKey := cfg, cfg, cfg
	noServer.ServerURL = "ocpp-core:8081"
	noManagement.ManagementURL = ""
	noKey.APIKey = ""

	for _, wrong := range []dallmann.Config{noServer, noManagement, noKey} {
		_, err := dallmann.New(wrong)
		if !errors.Is(err, dallmann.ErrConfig) {
			t.Errorf(wrongError, "New", err, dallmann.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	// The hexadecimal form of "octane-check-001".
	secret := "6f6374616e652d636865636b2d303031" //nolint:gosec // test

	err := target.RegisterStation(
		t.Context(), stationID, station(profile1, &secret))
	if err != nil {
		t.Fatal(err)
	}

	row := fake.rows[stationsPage+stationID]
	if len(fake.rows) != oneResult || fake.signIns != oneSignIn ||
		row.Get(usernameName) != stationID ||
		row.Get(passwordName) != "octane-check-001" {
		t.Errorf("%d sign-ins, rows %v", fake.signIns, fake.rows)
	}

	text := "text-of-ocpp-2.x"
	newer := station(profile1, &text)
	newer.OCPPVersion = control.Version21

	err = target.RegisterStation(t.Context(), stationID, newer)
	if err != nil || fake.rows[stationsPage+stationID].
		Get(passwordName) != text {
		t.Errorf("OCPP 2.1: %v, rows %v", err, fake.rows)
	}

	// Without a user name OCPP.Core forgets the password.
	err = target.RegisterStation(t.Context(), stationID, station(none, nil))
	if err != nil ||
		fake.rows[stationsPage+stationID].Get(usernameName) != "" {
		t.Errorf("no security: %v, rows %v", err, fake.rows)
	}
}

func TestTarget_RegisterStation_NotSupported(t *testing.T) {
	t.Parallel()

	serial := station(none, nil)
	serial.SerialNumber = "1"

	text, binary, notHex := "6f6374616e65", "00ff", "secret"
	long := strings.Repeat("61", tooLong)

	for name, test := range map[string]struct {
		id      string
		station control.Station
	}{
		"serial number":       {stationID, serial},
		"profile 2":           {stationID, station(profile2, &text)},
		"no password":         {stationID, station(profile1, nil)},
		"binary password":     {stationID, station(profile1, &binary)},
		"no hexadecimal form": {stationID, station(profile1, &notHex)},
		"long password":       {stationID, station(profile1, &long)},
		"slash":               {"CP/01", station(none, nil)},
		"new row":             {newRow, station(none, nil)},
	} {
		fake, cfg := start(t)

		err := newTarget(t, cfg).RegisterStation(
			t.Context(), test.id, test.station)
		if !errors.Is(err, control.ErrNotSupported) ||
			fake.signIns != none {
			t.Errorf(wrongError, name, err, control.ErrNotSupported)
		}
	}
}

// OCPP.Core takes the ids of two stations as the same when only the case of the
// letters differs, and changes nothing then.
func TestTarget_RegisterStation_OtherCase(t *testing.T) {
	t.Parallel()

	_, target := registered(t)

	err := target.RegisterStation(
		t.Context(), strings.ToLower(stationID), station(none, nil))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf(wrongError, "other case", err, control.ErrCSMSRefused)
	}
}

func TestTarget_SignIn(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)
	fake.signedIn = false

	err := target.RegisterStation(t.Context(), stationID, station(none, nil))
	if err != nil || fake.signIns != secondSignIn {
		t.Errorf("after a restart: %v, %d sign-ins", err, fake.signIns)
	}

	_, cfg := start(t)
	cfg.Password = "wrong"

	err = newTarget(t, cfg).RegisterStation(
		t.Context(), stationID, station(none, nil))
	if !errors.Is(err, control.ErrCSMSRefused) ||
		!strings.Contains(err.Error(), "Invalid login") {
		t.Errorf(wrongError, "wrong password", err, control.ErrCSMSRefused)
	}
}

// The session can end after the page of a form, and before the form.
func TestTarget_SignIn_BeforeForm(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)
	fake.expiring = true

	err := target.ProvisionIDToken(
		t.Context(), oneTag, idToken(accepted, nil))
	if err != nil || fake.signIns != secondSignIn ||
		fake.rows[tagsPage+oneTag] == nil {
		t.Errorf("store: %v, %d sign-ins, rows %v",
			err, fake.signIns, fake.rows)
	}

	fake.expiring = true

	err = target.ProvisionIDToken(t.Context(), oneTag, idToken(invalid, nil))
	if err != nil || fake.rows[tagsPage+oneTag] != nil {
		t.Errorf("remove: %v, rows %v", err, fake.rows)
	}
}

// All steps share one session of the web pages.
func TestTarget_Concurrent(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	var steps sync.WaitGroup

	failed := make([]error, manySteps)

	for number := range failed {
		steps.Go(func() {
			failed[number] = errors.Join(
				target.RegisterStation(t.Context(),
					fmt.Sprintf("CP%d", number), station(none, nil)),
				target.ProvisionIDToken(t.Context(),
					fmt.Sprintf("TAG%d", number), idToken(accepted, nil)))
		})
	}

	steps.Wait()

	err := errors.Join(failed...)
	if err != nil || len(fake.rows) != manySteps+manySteps ||
		fake.signIns != oneSignIn {
		t.Errorf("%v, %d rows and %d sign-ins, want %d and 1",
			err, len(fake.rows), fake.signIns, manySteps+manySteps)
	}
}

// A redirect of the server API must not take the API key to another host.
func TestTarget_SendCommand_Redirect(t *testing.T) {
	t.Parallel()

	other := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, req *http.Request) {
			t.Errorf("the other host got the key %q",
				req.Header.Get("X-Api-Key"))
		}))
	t.Cleanup(other.Close)

	server := httptest.NewServer(
		http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	t.Cleanup(server.Close)

	_, cfg := start(t)
	cfg.ServerURL = server.URL
	target := newTarget(t, cfg)

	err := target.RegisterStation(t.Context(), stationID, station(none, nil))
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf(wrongError, "redirect", err, control.ErrCSMSRefused)
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	_, cfg := start(t)
	cfg.ManagementURL = "http://127.0.0.1:1"

	err := newTarget(t, cfg).RegisterStation(
		t.Context(), stationID, station(none, nil))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf(wrongError, "no answer", err, control.ErrCSMSUnavailable)
	}
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)
	yesterday := time.Now().UTC().Add(-day).Format(time.DateOnly)

	grouped := idToken(accepted, date(t, "2099-01-01T00:00:00Z"))
	grouped.GroupID = "FAMILY"
	typed := idToken(accepted, nil)
	typed.Type = iso14443

	for name, test := range map[string]struct {
		token control.IDToken
		// want is the expiry date, whether it is blocked, and the group.
		want []string
	}{
		accepted: {idToken(accepted, nil), []string{"", notBlocked, ""}},
		blocked:  {idToken(blocked, nil), []string{"", "true", ""}},
		expired:  {idToken(expired, nil), []string{yesterday, notBlocked, ""}},
		"date":   {grouped, []string{"2098-12-31", notBlocked, "FAMILY"}},
		"type":   {typed, []string{"", notBlocked, ""}},
	} {
		err := target.ProvisionIDToken(t.Context(), oneTag, test.token)
		row := fake.rows[tagsPage+oneTag]
		got := []string{
			row.Get(expiryName), row.Get(blocked), row.Get(groupField),
		}

		if err != nil || !slices.Equal(got, test.want) {
			t.Errorf("%s: %v, row %v", name, err, row)
		}
	}
}

func TestTarget_ProvisionIDToken_Invalid(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	err := target.ProvisionIDToken(t.Context(), oneTag, idToken(accepted, nil))
	if err != nil {
		t.Fatal(err)
	}

	// The second time there is nothing to delete.
	for range secondSignIn {
		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(invalid, nil))
		if err != nil || len(fake.rows) != none {
			t.Errorf("Invalid: %v, rows %v", err, fake.rows)
		}
	}
}

func TestTarget_ProvisionIDToken_Errors(t *testing.T) {
	t.Parallel()

	account := idToken(accepted, nil)
	account.Account = json.RawMessage(empty)
	refused, broken := idToken(accepted, nil), idToken(accepted, nil)
	refused.GroupID, broken.GroupID = "refused", "broken"

	for name, test := range map[string]struct {
		want  error
		id    string
		token control.IDToken
	}{
		"account": {control.ErrNotSupported, oneTag, account},
		"slash":   {control.ErrNotSupported, "A/B", idToken(accepted, nil)},
		"new row": {control.ErrNotSupported, newRow, idToken(accepted, nil)},
		"status": {
			control.ErrNotSupported, oneTag, idToken("NoCredit", nil),
		},
		"time of the day": {
			control.ErrNotSupported, oneTag,
			idToken(accepted, date(t, "2099-01-01T10:00:00Z")),
		},
		"Accepted in the past": {
			control.ErrNotSupported, oneTag,
			idToken(accepted, date(t, "2020-01-01T00:00:00Z")),
		},
		"Expired in the future": {
			control.ErrNotSupported, oneTag,
			idToken(expired, date(t, "2099-01-01T00:00:00Z")),
		},
		"refused form": {control.ErrCSMSRefused, oneTag, refused},
		"error page":   {control.ErrCSMSRefused, oneTag, broken},
	} {
		_, cfg := start(t)

		err := newTarget(t, cfg).ProvisionIDToken(
			t.Context(), test.id, test.token)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	for _, test := range slices.Concat(commands(), variableCommands()) {
		fake.commands = nil

		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		if err != nil || strings.Join(fake.commands, "\n") != test.want {
			t.Errorf("%s: %v\n got %q\nwant %q",
				test.action, err, fake.commands, test.want)
		}
	}
}

// command is a command, and the request that OCPP.Core has to get for it.
type command struct{ action, payload, want string }

func commands() []command {
	return []command{
		{resetAction, softReset, getCommand + resetAction + stationPath},
		{
			resetAction, `{"type":"OnIdle"}`,
			getCommand + resetAction + stationPath,
		},
		{
			unlock, `{"connectorId":2}`,
			getCommand + unlock + stationPath + "/2",
		},
		{
			unlock, `{"evseId":3,"connectorId":1}`,
			getCommand + unlock + stationPath + "/3",
		},
		{
			remoteStart, `{"connectorId":1,"idTag":"A B"}`,
			getCommand + "StartTransaction" + stationPath + "/1/A%20B",
		},
		{
			requestStart,
			`{"evseId":1,"remoteStartId":7,
			"idToken":{"idToken":"AB","type":"ISO14443"}}`,
			getCommand + "StartTransaction" + stationPath + "/1/AB",
		},
	}
}

func variableCommands() []command {
	return []command{
		{
			getConfig, empty,
			postCommand + getVariables + stationPath + ` {"variables":[]}`,
		},
		{
			getConfig, `{"key":["K"]}`,
			postCommand + getVariables + stationPath +
				` {"variables":[{"variable":{"name":"K"}}]}`,
		},
		{
			"ChangeConfiguration", `{"key":"K","value":""}`,
			postCommand + setVariables + stationPath +
				` {"variables":[{"value":"","variable":{"name":"K"}}]}`,
		},
		{
			"GetBaseReport", `{"requestId":1,"reportBase":"FullInventory"}`,
			postCommand + getVariables + stationPath +
				` {"reportBase":"FullInventory","variables":[]}`,
		},
		{
			getVariables,
			`{"getVariableData":[{"attributeType":"Target",
			"component":{"name":"C","instance":"I",
			"evse":{"id":1,"connectorId":2}},"variable":{"name":"V"}}]}`,
			postCommand + getVariables + stationPath +
				` {"variables":[{"component":{"evse":{"connectorId":2,` +
				`"id":1},"name":"C","instance":"I"},"variable":{"name":"V"},` +
				`"attributeType":"Target"}]}`,
		},
		{
			setVariables,
			`{"setVariableData":[{"attributeValue":"5",
			"component":{"name":"C"},
			"variable":{"name":"V","instance":"I"}}]}`,
			postCommand + setVariables + stationPath +
				` {"variables":[{"component":{"name":"C"},"value":"5",` +
				`"variable":{"name":"V","instance":"I"}}]}`,
		},
	}
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	for _, test := range []struct{ action, payload string }{
		{"ClearCache", empty},
		{resetAction, `{"type":"Hard"}`},
		{resetAction, `{"type":"OnIdle","evseId":1}`},
		{unlock, `{"evseId":1,"connectorId":2}`},
		{unlock, `{"connectorId":"1"}`},
		{remoteStart, `{"idTag":"A"}`},
		{remoteStart, `{"connectorId":1,"idTag":"A/B"}`},
		{remoteStart, `{"connectorId":1,"idTag":"A","chargingProfile":{}}`},
		{
			requestStart,
			`{"evseId":1,"idToken":{"idToken":"A","type":"Central"}}`,
		},
		{requestStart, `{"groupIdToken":{}}`},
		{getConfig, customData},
		{"ChangeConfiguration", `{"key":1}`},
		{"GetBaseReport", customData},
		{getVariables, customData},
		{
			getVariables,
			`{"getVariableData":[{"variable":{"name":"V"},"value":"1"}]}`,
		},
		{setVariables, customData},
	} {
		err := target.SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, test.action+test.payload, err,
				control.ErrNotSupported)
		}
	}

	if len(fake.commands) != none {
		t.Errorf("commands %q, want none", fake.commands)
	}
}

func TestTarget_SendCommand_Errors(t *testing.T) {
	t.Parallel()

	const start = `{"connectorId":1,"idTag":"A"}`

	for name, test := range map[string]struct {
		want                    error
		station, action, answer string
		payload                 string
		status                  int
	}{
		"unknown station": {
			want: control.ErrUnknownStation, station: "CP02",
			action: resetAction, payload: softReset, answer: "", status: none,
		},
		"not connected": {
			want: control.ErrCSMSRefused, station: stationID,
			action: resetAction, payload: softReset, answer: "",
			status: http.StatusNotFound,
		},
		"wrong key": {
			want: control.ErrCSMSRefused, station: stationID,
			action: resetAction, payload: softReset, answer: "",
			status: http.StatusUnauthorized,
		},
		"tag not accepted": {
			want: control.ErrCSMSRefused, station: stationID,
			action: remoteStart, payload: start,
			answer: `{"status": "Rejected"}`, status: none,
		},
		"no JSON": {
			want: control.ErrCSMSRefused, station: stationID,
			action: remoteStart, payload: start, answer: "<html>",
			status: none,
		},
		"CALLERROR of the station": {
			want: nil, station: stationID,
			action: resetAction, payload: softReset,
			answer: `{"status": "CallError"}`, status: none,
		},
	} {
		fake, target := registered(t)
		fake.answer, fake.status = test.answer, test.status

		err := target.SendCommand(t.Context(), test.station, test.action,
			json.RawMessage(test.payload))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

// A station answers only after the control call has ended.
func TestTarget_SendCommand_Background(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	fake.hold = make(chan struct{})

	done := make(chan error, oneResult)
	cfg.CommandDone = func(_, _ string, err error) { done <- err }
	target := newTarget(t, cfg)

	err := target.RegisterStation(t.Context(), stationID, station(none, nil))
	if err != nil {
		t.Fatal(err)
	}

	err = target.SendCommand(t.Context(), stationID, resetAction,
		json.RawMessage(softReset))
	if err != nil {
		t.Fatal(err)
	}

	close(fake.hold)

	select {
	case err = <-done:
		if err != nil {
			t.Errorf("command = %v, want nil", err)
		}
	case <-time.After(waitForCommand):
		t.Error("the command did not finish")
	}
}
