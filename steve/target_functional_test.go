//go:build !unit && !integration

package steve_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/steve"
)

const (
	stationID  = "CP&01"
	reserveNow = "ReserveNow"
	noObject   = `[]`

	purposeField = "chargingProfilePurpose"

	user        = "admin"
	password    = "web-password"
	apiPassword = "api-password"
	csrf        = "token=1"

	accepted  = "Accepted"
	invalid   = "Invalid"
	expired   = "Expired"
	oneTag    = "TAG1"
	group     = "GROUP"
	noPayload = `{}`

	clearCache = "ClearCache"
	configure  = "ChangeConfiguration"
	localList  = "SendLocalList"

	maxTransactions = "maxActiveTransactionCount"
	passwordField   = "authPassword"

	// firstKey is the primary key of the first station and of the first tag.
	firstKey  = 1
	secondKey = 2

	oneSignIn           = 1
	signInsAfterRestart = 2
	none                = 0
	profile1            = 1
	oneResult           = 1
	eachTransaction     = "-1"
	unlimited           = -1
	expiryField         = "expiryDate"
	parentField         = "parentIdTag"
	idTagField          = "idTag"
	otherTag            = "A"
	waitForCommand      = 10 * time.Second

	wrongError = "%s: %v, want %v"
)

// station is a station of OCPP 1.6. A profile of 0 is none.
func station(profile int, hexPassword *string) control.Station {
	return control.Station{
		OCPPVersion: control.Version16, SecurityProfile: profile,
		BasicAuthPassword: hexPassword, SerialNumber: "", OrganizationName: "",
	}
}

// idToken is an id token of OCPP 1.6.
func idToken(
	status, groupID string,
	expiry *ocpp16types.DateTime,
) control.IDToken {
	return control.IDToken{
		OCPPVersion: control.Version16,
		Status:      status,
		GroupID:     groupID,
		GroupType:   "",
		ExpiryDate:  expiry,
		Type:        "",
		Account:     nil,
	}
}

// fakeSteve plays the web pages and the REST API that the adapter uses.
type fakeSteve struct {
	// stations and tags hold what SteVe stores, by the primary key.
	stations map[int]url.Values
	tags     map[int]map[string]any
	// commands holds the body of each operation, by the action.
	commands map[string]map[string]any
	// profiles are the stored charging profiles.
	profiles []url.Values
	// installed is the page with the certificates of a station.
	installed string
	// answer is what each operation answers. Empty: a success.
	answer string
	// hold delays the answer of each operation until it is closed.
	hold     chan struct{}
	signIns  int
	signedIn bool
	status   int
	mu       sync.Mutex
}

func (f *fakeSteve) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.TrimPrefix(req.URL.Path, "/steve")

	switch {
	case strings.HasPrefix(path, "/api/v1/"):
		f.api(writer, req, strings.TrimPrefix(path, "/api/v1/"))
	case path == "/manager/signin":
		f.signIn(writer, req)
	case !f.signedIn:
		http.Redirect(writer, req, "/steve/manager/signin", http.StatusFound)
	case path == "/manager/chargingProfiles/add" &&
		req.Method == http.MethodPost:
		f.storeProfile(writer, req)
	case path == "/manager/chargingProfiles/query":
		f.findProfile(writer, req.URL.Query().Get("description"))
	case path == "/manager/certificates/installed":
		_, _ = writer.Write([]byte(f.installed))
	case req.Method == http.MethodPost:
		f.store(writer, req, path)
	default:
		f.list(writer)
	}
}

func (f *fakeSteve) signIn(writer http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodGet {
		_, _ = fmt.Fprintf(writer, `<input name="_csrf" value="%s"/>`, csrf)

		return
	}

	if req.FormValue("_csrf") != csrf || req.FormValue("username") != user ||
		req.FormValue("password") != password {
		http.Redirect(
			writer, req, "/steve/manager/signin?error", http.StatusFound)

		return
	}

	f.signIns++
	f.signedIn = true

	http.Redirect(writer, req, "/steve/", http.StatusFound)
}

func (f *fakeSteve) list(writer http.ResponseWriter) {
	_, _ = fmt.Fprintf(writer, `<input name="_csrf" value="%s"/>`, csrf)

	for key, fields := range f.stations {
		name := strings.ReplaceAll(fields.Get("chargeBoxId"), "&", "&amp;")
		_, _ = fmt.Fprintf(writer,
			`<a href="/steve/manager/chargepoints/details/%d">%s</a>`,
			key, name)
	}
}

func (f *fakeSteve) store(
	writer http.ResponseWriter,
	req *http.Request,
	path string,
) {
	_ = req.ParseForm()
	fields := maps.Clone(req.PostForm)

	if fields.Get("_csrf") != csrf || !fields.Has("address.city") ||
		fields.Get(passwordField) == "short" {
		_, _ = writer.Write([]byte(`<div class="error"><li>must be
			between 16 &amp; 20</li></div>`))

		return
	}

	key, _ := strconv.Atoi(fields.Get("chargeBoxPk"))

	switch {
	case path == "/manager/chargepoints/add/single" && fields.Has("add"):
		key = len(f.stations) + firstKey
	case path == "/manager/chargepoints/update" && fields.Has("update"):
	default:
		http.NotFound(writer, req)

		return
	}

	f.stations[key] = fields

	http.Redirect(writer, req, "/steve/manager/chargepoints", http.StatusFound)
}

func (f *fakeSteve) api(
	writer http.ResponseWriter,
	req *http.Request,
	path string,
) {
	name, secret, _ := req.BasicAuth()
	if name != user || secret != apiPassword {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	if f.status != none {
		writer.WriteHeader(f.status)
		_, _ = writer.Write([]byte(`{"message":"no"}`))

		return
	}

	action, isCommand := strings.CutPrefix(path, "operations/")
	if isCommand {
		f.command(writer, req, action)

		return
	}

	f.tag(writer, req, path)
}

func (f *fakeSteve) command(
	writer http.ResponseWriter,
	req *http.Request,
	action string,
) {
	var body map[string]any

	_ = json.NewDecoder(req.Body).Decode(&body)
	f.commands[action] = body

	if f.hold != nil {
		f.mu.Unlock()
		<-f.hold
		f.mu.Lock()
	}

	if f.answer == "" {
		f.answer = `{"exceptions":[]}`
	}

	_, _ = writer.Write([]byte(f.answer))
}

func (f *fakeSteve) tag(
	writer http.ResponseWriter,
	req *http.Request,
	path string,
) {
	_, text, hasKey := strings.Cut(path, "/")
	key := len(f.tags) + firstKey

	if hasKey {
		key, _ = strconv.Atoi(strings.TrimSuffix(text, "/expire"))
	}

	switch req.Method {
	case http.MethodGet:
		f.findTag(writer, req.URL.Query().Get(idTagField))

		return
	case http.MethodDelete:
		delete(f.tags, key)
	case http.MethodPatch:
		f.tags[key]["expired"] = true
	default:
		var body map[string]any

		_ = json.NewDecoder(req.Body).Decode(&body)
		body["ocppTagPk"] = key
		f.tags[key] = body
	}

	writeJSON(writer, f.tags[key])
}

func (f *fakeSteve) findTag(writer http.ResponseWriter, idTag string) {
	rows := []map[string]any{}

	for _, row := range f.tags {
		if strings.EqualFold(fmt.Sprint(row[idTagField]), idTag) {
			rows = append(rows, row)
		}
	}

	writeJSON(writer, rows)
}

func writeJSON(writer http.ResponseWriter, value any) {
	text, err := json.Marshal(value)
	if err != nil {
		text = []byte(err.Error())
	}

	_, _ = writer.Write(text)
}

// start returns a fake SteVe, its address, and the configuration of a Target
// for it.
func start(t *testing.T) (*fakeSteve, steve.Config) {
	t.Helper()

	fake := newFake()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	return fake, config(t, server.Client(), server.URL)
}

func newFake() *fakeSteve {
	return &fakeSteve{
		stations: map[int]url.Values{}, tags: map[int]map[string]any{},
		profiles: nil, installed: "",
		commands: map[string]map[string]any{}, answer: "", hold: nil,
		signIns: none, signedIn: false, status: none,
		mu: sync.Mutex{},
	}
}

func config(t *testing.T, client *http.Client, address string) steve.Config {
	t.Helper()

	return steve.Config{
		HTTPClient: client, URL: address + "/steve/",
		User: user, Password: password, APIPassword: apiPassword,
		CommandDone: func(_, _ string, err error) {
			t.Errorf("a command outlived its call: %v", err)
		},
	}
}

func newTarget(t *testing.T, cfg steve.Config) *steve.Target {
	t.Helper()

	target, err := steve.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func registered(t *testing.T) (*fakeSteve, *steve.Target) {
	t.Helper()

	fake, cfg := start(t)

	return fake, registeredWith(t, cfg)
}

func registeredWith(t *testing.T, cfg steve.Config) *steve.Target {
	t.Helper()

	target := newTarget(t, cfg)

	err := target.RegisterStation(
		t.Context(), stationID, station(none, nil))
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	_, cfg := start(t)

	noURL, noPassword := cfg, cfg
	noURL.URL = "steve:8180"
	noPassword.APIPassword = ""

	for _, wrong := range []steve.Config{noURL, noPassword} {
		_, err := steve.New(wrong)
		if !errors.Is(err, steve.ErrConfig) {
			t.Errorf("New(%+v) = %v, want %v", wrong, err, steve.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	first := fake.stations[firstKey]
	if first.Get("chargeBoxId") != stationID ||
		first.Get("registrationStatus") != "ACCEPTED" ||
		first.Get("securityProfile") != "Profile_0" ||
		first.Has(passwordField) {
		t.Errorf("new station: %v", first)
	}

	// The hexadecimal form of "octane-check-001".
	secret := "6f6374616e652d636865636b2d303031" //nolint:gosec // test

	err := target.RegisterStation(
		t.Context(), stationID, station(profile1, &secret))
	if err != nil {
		t.Fatal(err)
	}

	second := fake.stations[firstKey]
	if len(fake.stations) != firstKey || fake.signIns != oneSignIn ||
		second.Get("securityProfile") != "Profile_1" ||
		second.Get(passwordField) != "octane-check-001" {
		t.Errorf("%d sign-ins, stations %v", fake.signIns, fake.stations)
	}
}

func TestTarget_RegisterStation_Errors(t *testing.T) {
	t.Parallel()

	version201 := station(none, nil)
	version201.OCPPVersion = control.Version201

	noText, notHex, short := "00ff", "secret", "73686f7274"

	for name, test := range map[string]struct {
		want    error
		station control.Station
	}{
		"OCPP 2.0.1": {
			control.ErrNotSupported, version201,
		},
		"binary password": {
			control.ErrNotSupported,
			station(none, &noText),
		},
		"password not in hexadecimal form": {
			control.ErrNotSupported,
			station(none, &notHex),
		},
		"refused form": {
			control.ErrCSMSRefused,
			station(none, &short),
		},
	} {
		_, cfg := start(t)

		err := newTarget(t, cfg).RegisterStation(
			t.Context(), stationID, test.station)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}

		if name == "refused form" &&
			!strings.HasSuffix(err.Error(), ": must be between 16 & 20") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTarget_SignIn_Refused(t *testing.T) {
	t.Parallel()

	_, cfg := start(t)
	cfg.Password = "wrong"

	err := newTarget(t, cfg).RegisterStation(
		t.Context(), stationID, station(none, nil))
	if !errors.Is(err, control.ErrCSMSRefused) ||
		!strings.Contains(err.Error(), "sign in to SteVe") {
		t.Errorf("RegisterStation = %v", err)
	}
}

// A session ends when SteVe restarts. The adapter then signs in again.
func TestTarget_SignIn_Again(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)
	fake.signedIn = false

	err := target.RegisterStation(
		t.Context(), stationID, station(none, nil))
	if err != nil || fake.signIns != signInsAfterRestart {
		t.Errorf("RegisterStation = %v, %d sign-ins", err, fake.signIns)
	}
}

func date(t *testing.T) *ocpp16types.DateTime {
	t.Helper()

	value, err := ocpp16types.NewDateTime("2030-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	return &value
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	// The steps share one tag: each one replaces what the last one stored.
	for _, step := range []struct {
		field, want string
		token       control.IDToken
	}{
		{maxTransactions, eachTransaction, idToken(accepted, "", nil)},
		{maxTransactions, "0", idToken("Blocked", "", nil)},
		{maxTransactions, eachTransaction, idToken(expired, "", nil)},
		{"expired", "true", idToken(expired, "", nil)},
		{expiryField, "2030-01-01T00:00:00Z", idToken(accepted, "", date(t))},
		{expiryField, "<nil>", idToken(accepted, group, nil)},
		{parentField, group, idToken(accepted, group, nil)},
	} {
		err := target.ProvisionIDToken(t.Context(), oneTag, step.token)
		if err != nil {
			t.Fatalf("%+v: %v", step.token, err)
		}

		got := fmt.Sprint(fake.tags[firstKey][step.field])
		if got != step.want {
			t.Errorf("%+v: %s = %s, want %s",
				step.token, step.field, got, step.want)
		}
	}

	if len(fake.tags) != secondKey ||
		fake.tags[secondKey][idTagField] != group {
		t.Errorf("tags: %v", fake.tags)
	}
}

func TestTarget_ProvisionIDToken_Invalid(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	// The second Invalid finds no tag.
	for _, status := range []string{accepted, invalid, invalid} {
		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(status, "", nil))
		if err != nil || (fake.tags[firstKey] != nil) != (status == accepted) {
			t.Errorf("%s: %v, tags %v", status, err, fake.tags)
		}
	}
}

func TestTarget_ProvisionIDToken_Errors(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	target := newTarget(t, cfg)

	typed := idToken(accepted, "", nil)
	typed.OCPPVersion = control.Version201
	typed.Type = "ISO14443"

	for name, test := range map[string]struct {
		text  string
		token control.IDToken
	}{
		"type":       {otherTag, typed},
		"characters": {"A/B", idToken(accepted, "", nil)},
		"past date": {
			otherTag, idToken(expired, "", date(t)),
		},
	} {
		err := target.ProvisionIDToken(t.Context(), test.text, test.token)
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, name, err, control.ErrNotSupported)
		}
	}

	fake.status = http.StatusInternalServerError

	err := target.ProvisionIDToken(
		t.Context(), otherTag, idToken(accepted, "", nil))
	if !errors.Is(err, control.ErrCSMSRefused) ||
		!strings.Contains(err.Error(), `HTTP 500: {"message":"no"}`) {
		t.Errorf("HTTP 500: %v", err)
	}
}

// commandCase is a payload of an action, and the body that SteVe takes for it.
type commandCase struct{ action, payload, want string }

func commandCases() []commandCase {
	return []commandCase{
		{clearCache, noPayload, noPayload},
		{
			"ChangeAvailability", `{"connectorId":1,"type":"Operative"}`,
			`{"connectorId":1,"availType":"Operative"}`,
		},
		{
			configure, `{"key":"HeartbeatInterval","value":"60"}`,
			`{"keyType":"CUSTOM","customConfKey":"HeartbeatInterval",
				"value":"60"}`,
		},
		{
			configure,
			`{"key":"AuthorizationKey","value":"6f6374616e65"}`,
			`{"keyType":"CUSTOM","customConfKey":"AuthorizationKey",
				"value":"octane"}`,
		},
		{
			"ClearChargingProfile", `{"id":4}`,
			`{"filterType":"ChargingProfileId","chargingProfilePk":4}`,
		},
		{
			"ClearChargingProfile", `{"stackLevel":2}`,
			`{"filterType":"OtherParameters","stackLevel":2}`,
		},
		{"GetConfiguration", `{"key":["A"]}`, `{"confKeyList":["A"]}`},
		{
			"GetLog", `{"logType":"SecurityLog","requestId":7,
				"log":{"remoteLocation":"ftp://a"}}`,
			`{"logType":"SecurityLog","location":"ftp://a"}`,
		},
		{
			reserveNow, `{"connectorId":1,"idTag":"TAG1","reservationId":3,
				"parentIdTag":"group","expiryDate":"2030-01-01T00:00:00Z"}`,
			`{"connectorId":1,"idTag":"TAG1","expiry":"2030-01-01T00:00:00Z"}`,
		},
		{
			localList, `{"listVersion":2,"updateType":"Full"}`,
			`{"listVersion":2,"updateType":"Full",
				"sendEmptyListWhenFull":true}`,
		},
		{
			localList, `{"listVersion":2,"updateType":"Full",
				"localAuthorizationList":[]}`,
			`{"listVersion":2,"updateType":"Full",
				"sendEmptyListWhenFull":true}`,
		},
		{
			localList, `{"listVersion":3,"updateType":"Differential",
				"localAuthorizationList":[{"idTag":"A"},
				{"idTag":"tag1","idTagInfo":{` + groupInfo + `}}]}`,
			`{"listVersion":3,"updateType":"Differential",
				"addUpdateList":["tag1"],"deleteList":["A"]}`,
		},
		{
			"SignedUpdateFirmware", `{"requestId":1,"retries":2,"firmware":{
				"location":"https://a","signature":"s"}}`,
			`{"retries":2,"location":"https://a","signature":"s"}`,
		},
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for _, test := range commandCases() {
		fake, target := registered(t)
		fake.tags[firstKey] = groupTag()

		err := target.SendCommand(
			t.Context(), stationID, test.action, json.RawMessage(test.payload))
		if err != nil {
			t.Errorf("%s %s: %v", test.action, test.payload, err)
		}

		checkCommand(t, test.action, fake.commands[test.action], test.want)
	}
}

// groupInfo is what SteVe sends about a [groupTag].
const groupInfo = `"status":"Accepted","parentIdTag":"group"`

// groupTag is a tag as SteVe has it: accepted, and in a group.
func groupTag() map[string]any {
	return map[string]any{
		"ocppTagPk": firstKey, idTagField: oneTag, parentField: group,
		maxTransactions: unlimited,
	}
}

// A local list that says something else about a tag than SteVe stores.
func TestTarget_SendCommand_LocalList(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)
	fake.tags[firstKey] = groupTag()

	const blocked = `"status":"Blocked","parentIdTag":"group"`

	check := func(idTag, info string, want error) {
		err := target.SendCommand(t.Context(), stationID, localList,
			json.RawMessage(`{"listVersion":3,"updateType":"Differential",
				"localAuthorizationList":[{"idTag":"`+idTag+`",
				"idTagInfo":{`+info+`}}]}`))
		if !errors.Is(err, want) {
			t.Errorf(wrongError, info, err, want)
		}
	}

	for info, idTag := range map[string]string{
		`"status":"Accepted"`:                              "new",
		`"status":"Accepted","parentIdTag":""`:             oneTag,
		`"status":"Accepted","parentIdTag":"other"`:        oneTag,
		groupInfo + `,"x":"y"`:                             oneTag,
		groupInfo + `,"expiryDate":"2099-01-01T00:00:00Z"`: oneTag,
		blocked: oneTag,
	} {
		check(idTag, info, control.ErrNotSupported)
	}

	fake.tags[firstKey][maxTransactions] = none

	check(oneTag, blocked, nil)

	fake.tags[firstKey] = groupTag()
	fake.tags[firstKey][expiryField] = "2020-01-01T00:00:00Z"

	const over = `"status":"Expired","parentIdTag":"GROUP",
		"expiryDate":"2020-01-01T00:00:00.000Z"`

	check(oneTag, over, nil)
}

func TestTarget_SendCommand_NotSupported(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	for _, test := range []struct{ action, payload string }{
		{"CertificateSigned", `{"certificateChain":"A"}`},
		{"ClearCache", `{"other":1}`},
		{reserveNow, `{"idTag":"A","expiryDate":"2020-01-01T00:00:00Z"}`},
		{reserveNow, `{"idTag":"A","parentIdTag":"B"}`},
		{configure, `{"key":"AuthorizationKey","value":"00"}`},
		{localList, `{"updateType":"Full"}`},
		{localList, `{"listVersion":2,"updateType":"Full","other":1}`},
		{setProfile, `{"csChargingProfiles":{
			"chargingProfilePurpose":"TxProfile"}}`},
		{setProfile, `{"connectorId":1,"other":1,"csChargingProfiles":{
			"chargingProfilePurpose":"TxProfile"}}`},
		{remoteStart, `{"idTag":"A","other":1}`},
		{remoteStart, `{"idTag":"A","chargingProfile":{"transactionId":9,
			"chargingProfilePurpose":"TxProfile"}}`},
		{deleteCertificate, `{"certificateHashData":{},"other":1}`},
	} {
		err := target.SendCommand(
			t.Context(), stationID, test.action, json.RawMessage(test.payload))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s %s: %v, want %v",
				test.action, test.payload, err, control.ErrNotSupported)
		}
	}

	if len(fake.commands) != none {
		t.Errorf("commands: %v", fake.commands)
	}
}

func TestTarget_SendCommand_Refused(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)
	send := func(name string) error {
		return target.SendCommand(
			t.Context(), name, clearCache, json.RawMessage(noPayload))
	}

	err := send("CP")
	if !errors.Is(err, control.ErrUnknownStation) {
		t.Errorf("unknown station: %v", err)
	}

	fake.answer = `{"exceptions":[{"exceptionMessage":"it went away"}]}`

	err = send(stationID)
	if !errors.Is(err, control.ErrCSMSRefused) ||
		!strings.Contains(err.Error(), "it went away") {
		t.Errorf("exception: %v", err)
	}

	fake.answer = "<html>"

	err = send(stationID)
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf("no JSON: %v", err)
	}
}

// SteVe answers a command only when the station has answered it. SendCommand
// does not wait for that.
func TestTarget_SendCommand_DoesNotWait(t *testing.T) {
	t.Parallel()

	fake, cfg := start(t)
	done := make(chan error, oneResult)
	cfg.CommandDone = func(_, _ string, err error) { done <- err }
	target := newTarget(t, cfg)

	err := target.RegisterStation(
		t.Context(), stationID, station(none, nil))
	if err != nil {
		t.Fatal(err)
	}

	fake.hold = make(chan struct{})

	err = target.SendCommand(
		t.Context(), stationID, clearCache, json.RawMessage(noPayload))
	if err != nil {
		t.Fatal(err)
	}

	close(fake.hold)

	select {
	case err = <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(waitForCommand):
		t.Error("the command did not end")
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	_, cfg := start(t)
	cfg.URL = "http://127.0.0.1:1"
	target := newTarget(t, cfg)

	for name, err := range map[string]error{
		"web": target.RegisterStation(
			t.Context(), stationID, station(none, nil)),
		"API": target.ProvisionIDToken(
			t.Context(), otherTag, idToken(accepted, "", nil)),
	} {
		if !errors.Is(err, control.ErrCSMSUnavailable) {
			t.Errorf(wrongError, name, err, control.ErrCSMSUnavailable)
		}
	}
}
