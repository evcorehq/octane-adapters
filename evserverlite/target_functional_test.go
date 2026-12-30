//go:build !unit && !integration

package evserverlite_test

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/evserverlite"
)

const (
	stationID = "CP01"
	oneTag    = "TAG1"
	group     = "FAMILY"

	accepted    = "Accepted"
	blocked     = "Blocked"
	expired     = "Expired"
	invalid     = "Invalid"
	resetAction = "Reset"
	softReset   = `{"type":"Soft"}`
	softPayload = `"payload":` + softReset + `}`
	noFields    = "{}"
	newLine     = "\n"
	noBody      = " null"

	// The requests, as method, path and body.
	signIn      = "POST /api/v1/auth/app/signin"
	create      = "POST /api/v1/stations"
	change      = "PUT /api/v1/stations/CP01"
	setSecurity = "PUT /api/v1/stations/CP01/security"
	find        = "GET /api/v1/stations/CP01"
	saveTag     = "POST /api/v1/tokens"
	remove      = "DELETE /api/v1/stations/CP01"
	deleteTag   = "DELETE /api/v1/tokens/TAG1"
	send        = "POST /api/v1/stations/CP01/commands"
	certificate = "POST /api/v1/stations/CP01/certificate/commands"

	signedIn = signIn +
		` {"tenant":"octane","email":"a@example.com","password":"secret"}`
	created = create + ` {"id":"CP01","name":"CP01","ocppProtocol":"1.6"}`
	accepts = change + ` {"name":"CP01","ocppProtocol":"1.6",` +
		`"bootPolicy":"Accepted","enabled":true}`
	unsecured = setSecurity + ` {"securityProfile":0,"sendToStation":false}`

	online   = `{"ocpp_version":"1.6","connected":true}`
	online2  = `{"ocpp_version":"2.0.1","connected":true}`
	offline  = `{"ocpp_version":"1.6","connected":false}`
	noObject = "["

	longAgo = "2020-01-01T00:00:00Z"
	future  = "2090-01-02T03:04:05Z"

	wrongError = "%s: %v, want %v"
	wrongCalls = "%s:\n got %s\nwant %s"

	none     = 0
	profile1 = 1
	once     = 1
)

// reply is one answer of the fake.
type reply struct {
	body   string
	status int
}

// fakeServer answers each request with the reply for its method and path. One
// without a reply gets the status 404.
type fakeServer struct {
	replies map[string]reply
	calls   []string
	tokens  int
	mu      sync.Mutex
}

func (f *fakeServer) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	route := req.Method + " " + req.URL.Path

	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls,
		strings.TrimSuffix(route+" "+string(body), noBody))

	cookie, err := req.Cookie("XSRF-TOKEN")

	switch {
	case err != nil || cookie.Value != req.Header.Get("X-Xsrf-Token"):
		writer.WriteHeader(http.StatusForbidden)
	case route == signIn:
		f.signIn(writer)
	case req.Header.Get("Authorization") != "Bearer "+f.token():
		writer.WriteHeader(http.StatusUnauthorized)
	default:
		answer, found := f.replies[route]
		if !found {
			answer.status = http.StatusNotFound
		}

		writer.WriteHeader(answer.status)
		_, _ = io.WriteString(writer, answer.body)
	}
}

// signIn answers a sign-in with a new access token.
func (f *fakeServer) signIn(writer http.ResponseWriter) {
	if answer, found := f.replies[signIn]; found {
		writer.WriteHeader(answer.status)
		_, _ = io.WriteString(writer, answer.body)

		return
	}

	f.tokens++
	_, _ = io.WriteString(writer, `{"token":"`+f.token()+`"}`)
}

// token returns the access token that the fake takes.
func (f *fakeServer) token() string {
	return strings.Repeat("x", f.tokens)
}

// newServer returns a fake that has the station, and the replies.
func newServer(replies map[string]reply) *fakeServer {
	done := reply{body: noFields, status: http.StatusOK}
	all := map[string]reply{
		create: done, change: done, setSecurity: done, saveTag: done,
		deleteTag: done, send: done, certificate: done,
		find: {body: online, status: http.StatusOK},
	}
	maps.Copy(all, replies)

	return &fakeServer{
		replies: all, calls: nil, tokens: none, mu: sync.Mutex{},
	}
}

// start returns a Target for the fake.
func start(t *testing.T, fake http.Handler) *evserverlite.Target {
	t.Helper()

	return startWith(t, fake, func(string, string, error) {})
}

// startWith is start with a function for the end of each change of a password.
func startWith(
	t *testing.T,
	fake http.Handler,
	done func(stationID, action string, err error),
) *evserverlite.Target {
	t.Helper()

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	cfg := config(server.URL + "/")
	cfg.HTTPClient = server.Client()
	cfg.CommandDone = done

	target, err := evserverlite.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func config(address string) evserverlite.Config {
	return evserverlite.Config{
		HTTPClient:  http.DefaultClient,
		CommandDone: func(string, string, error) {},
		URL:         address, Tenant: "octane",
		Email: "a@example.com", Password: "secret",
	}
}

// checkCalls compares the requests that the fake got, after the sign-in.
func checkCalls(t *testing.T, name string, fake *fakeServer, want ...string) {
	t.Helper()

	fake.mu.Lock()
	defer fake.mu.Unlock()

	if len(want) != none {
		want = slices.Insert(want, none, signedIn)
	}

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

func idToken(t *testing.T, status, expiry string) control.IDToken {
	t.Helper()

	token := control.IDToken{
		OCPPVersion: control.Version16,
		Status:      status,
		ExpiryDate:  nil,
		Type:        "",
		GroupID:     "",
		GroupType:   "",
		Account:     nil,
	}

	if expiry != "" {
		date, err := ocpp16types.NewDateTime(expiry)
		if err != nil {
			t.Fatal(err)
		}

		token.ExpiryDate = &date
	}

	return token
}

func TestNew_Config(t *testing.T) {
	t.Parallel()

	noPassword := config("http://ev-server:8080")
	noPassword.Password = ""

	for name, cfg := range map[string]evserverlite.Config{
		"no scheme": config("ev-server:8080"), "no password": noPassword,
	} {
		_, err := evserverlite.New(cfg)
		checkError(t, name, err, evserverlite.ErrConfig)
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	fake := newServer(nil)

	err := start(t, fake).RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "new", err, nil)
	checkCalls(t, "new", fake, created, accepts, unsecured)
}

// A known station is made anew, so that it has a password that the adapter can
// read, and nothing of an earlier story.
func TestTarget_RegisterStation_Known(t *testing.T) {
	t.Parallel()

	fake := newServer(map[string]reply{
		create: {body: noFields, status: http.StatusConflict},
		remove: {body: noFields, status: http.StatusOK},
	})

	err := start(t, fake).RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "known", err, control.ErrCSMSRefused)
	checkCalls(t, "known", fake, created, remove, created)

	fake = newServer(map[string]reply{
		create: {body: noFields, status: http.StatusConflict},
		remove: {body: noFields, status: http.StatusBadRequest},
	})

	err = start(t, fake).RegisterStation(
		t.Context(), stationID, station(control.Version16))
	checkError(t, "kept", err, control.ErrCSMSRefused)
}

// The server makes the password itself: 20 bytes in hexadecimal digits. OCPP
// 1.6 has these digits in AuthorizationKey, and OCPP 2.0.1 has them as a text.
func TestTarget_RegisterStationPassword(t *testing.T) {
	t.Parallel()

	const made = "000102030405060708090a0b0c0d0e0f10111213"

	for _, version := range []string{control.Version16, control.Version201} {
		fake := newServer(map[string]reply{
			create: {body: `{"secret":"` + made + `"}`, status: http.StatusOK},
		})
		password := "of the story"
		secured := station(version)
		secured.SecurityProfile = profile1
		secured.BasicAuthPassword = &password

		got, err := start(t, fake).RegisterStationPassword(
			t.Context(), stationID, secured)
		checkError(t, version, err, nil)

		if got != made {
			t.Errorf("password for %s = %q, want %q", version, got, made)
		}

		if last := fake.calls[len(fake.calls)-once]; last != setSecurity+
			` {"securityProfile":1,"sendToStation":false}` {
			t.Errorf("last request: %s", last)
		}
	}
}

func TestTarget_RegisterStation_Refused(t *testing.T) {
	t.Parallel()

	fake := newServer(nil)

	err := start(t, fake).RegisterStation(
		t.Context(), stationID, station(control.Version21))
	checkError(t, "OCPP 2.1", err, control.ErrNotSupported)
	checkCalls(t, "OCPP 2.1", fake)

	for _, route := range []string{signIn, create, change, setSecurity} {
		fake := newServer(map[string]reply{
			route: {body: noFields, status: http.StatusBadRequest},
		})

		err := start(t, fake).RegisterStation(
			t.Context(), stationID, station(control.Version201))
		checkError(t, route, err, control.ErrCSMSRefused)
	}
}

func TestTarget_SetBootNotification(t *testing.T) {
	t.Parallel()

	fake := newServer(nil)
	target := start(t, fake)
	answer := control.BootNotification{
		Status: ocpp16types.RegistrationStatusPending, Interval: nil,
	}

	err := target.SetBootNotification(t.Context(), stationID, answer)
	checkError(t, "Pending", err, nil)
	checkCalls(t, "Pending", fake,
		change+` {"name":"CP01","bootPolicy":"Pending","enabled":true}`)

	err = target.SetBootNotification(t.Context(), "CP02", answer)
	checkError(t, "unknown", err, control.ErrUnknownStation)
}

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	grouped := idToken(t, accepted, future)
	grouped.GroupID = group

	for name, test := range map[string]struct {
		call  string
		token control.IDToken
	}{
		accepted: {
			saveTag + ` {"uid":"TAG1","enabled":true}`,
			idToken(t, accepted, ""),
		},
		blocked: {
			saveTag + ` {"uid":"TAG1","enabled":false}`,
			idToken(t, blocked, ""),
		},
		expired: {
			saveTag + ` {"uid":"TAG1","expiresAt":"` + longAgo +
				`","enabled":true}`,
			idToken(t, expired, ""),
		},
		group: {
			saveTag + ` {"uid":"TAG1","expiresAt":"` + future +
				`","parentIdTag":"FAMILY","enabled":true}`,
			grouped,
		},
		invalid: {deleteTag, idToken(t, invalid, "")},
	} {
		fake := newServer(nil)

		err := start(t, fake).ProvisionIDToken(t.Context(), oneTag, test.token)
		checkError(t, name, err, nil)
		checkCalls(t, name, fake, test.call)
	}
}

// An Invalid id token is one that the server does not have, so there is nothing
// to delete in most stories.
func TestTarget_ProvisionIDToken_Unknown(t *testing.T) {
	t.Parallel()

	target := start(t, newServer(nil))

	err := target.ProvisionIDToken(
		t.Context(), "TAG2", idToken(t, invalid, ""))
	checkError(t, invalid, err, nil)
}

func TestTarget_ProvisionIDToken_NotSupported(t *testing.T) {
	t.Parallel()

	typed, grouped := idToken(t, accepted, ""), idToken(t, accepted, "")
	typed.OCPPVersion = control.Version201
	typed.Type = "MacAddress"
	grouped.GroupID = "a group"
	typedGroup := idToken(t, accepted, "")
	typedGroup.OCPPVersion, typedGroup.Type = control.Version201, "ISO14443"
	typedGroup.GroupID, typedGroup.GroupType = group, "Local"
	newer := idToken(t, accepted, "")
	newer.OCPPVersion, newer.Type = control.Version21, "ISO14443"

	for name, test := range map[string]struct {
		id    string
		token control.IDToken
	}{
		"id":            {"TAG 1", idToken(t, accepted, "")},
		"type":          {oneTag, typed},
		"version":       {oneTag, newer},
		"group":         {oneTag, grouped},
		"group type":    {oneTag, typedGroup},
		"past Accepted": {oneTag, idToken(t, accepted, longAgo)},
		"valid Expired": {oneTag, idToken(t, expired, future)},
		"other status":  {oneTag, idToken(t, "NoCredit", "")},
	} {
		fake := newServer(nil)

		err := start(t, fake).ProvisionIDToken(t.Context(), test.id, test.token)
		checkError(t, name, err, control.ErrNotSupported)
		checkCalls(t, name, fake)
	}
}

// The server cannot store the answer to a reservation without an EVSE.
func TestTarget_SendCommand_ReserveNow(t *testing.T) {
	t.Parallel()

	for payload, want := range map[string]error{
		`{"id":1}`:                            control.ErrNotSupported,
		`{"id":1,"evseId":1}`:                 nil,
		`{"reservationId":1,"connectorId":0}`: nil,
	} {
		fake := newServer(map[string]reply{
			find: {body: online, status: http.StatusOK},
		})

		err := start(t, fake).SendCommand(
			t.Context(), stationID, "ReserveNow", json.RawMessage(payload))
		checkError(t, payload, err, want)
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, state, call string }{
		{resetAction, online, send + ` {"action":"Reset","ocppVersion":"1.6",` +
			softPayload},
		{resetAction, online2, send +
			` {"action":"Reset","ocppVersion":"2.0.1",` + softPayload},
	} {
		fake := newServer(map[string]reply{
			find: {body: test.state, status: http.StatusOK},
		})

		err := start(t, fake).SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(softReset))
		checkError(t, test.action, err, nil)
		checkCalls(t, test.action, fake, find, test.call)
	}
}

func TestTarget_SendCommand_Refused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want            error
		station, action string
		state, answer   string
	}{
		"unknown station": {
			control.ErrUnknownStation, "CP02", resetAction, online, "",
		},
		"not connected": {
			control.ErrCSMSRefused, stationID, resetAction, offline, "",
		},
		"wrong answer": {
			control.ErrCSMSRefused, stationID, resetAction, noObject, "",
		},
		"wrong payload": {
			control.ErrCSMSRefused, stationID, resetAction, online,
			`{"detail":"Paramètre manquant : type"}`,
		},
		"security setting": {
			control.ErrNotSupported, stationID, "ChangeConfiguration", online,
			`{"detail":"This security parameter is changed from the ` +
				`charging station’s Security section."}`,
		},
	} {
		fake := newServer(map[string]reply{
			find: {body: test.state, status: http.StatusOK},
			send: {body: test.answer, status: http.StatusBadRequest},
		})

		err := start(t, fake).SendCommand(t.Context(), test.station,
			test.action, json.RawMessage(noFields))
		checkError(t, name, err, test.want)
	}
}

// The server ends a session, for example when it starts again.
func TestTarget_SignInAgain(t *testing.T) {
	t.Parallel()

	fake := newServer(nil)
	target := start(t, fake)

	for range []int{none, once} {
		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(t, invalid, ""))
		checkError(t, "provision", err, nil)

		fake.mu.Lock()
		fake.tokens += once
		fake.mu.Unlock()
	}

	checkCalls(t, "again", fake, deleteTag, deleteTag, signedIn, deleteTag)
}

func TestTarget_CSMSUnavailable(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()

	target, err := evserverlite.New(config(server.URL))
	if err != nil {
		t.Fatal(err)
	}

	err = target.ProvisionIDToken(
		t.Context(), oneTag, idToken(t, accepted, ""))
	checkError(t, "closed", err, control.ErrCSMSUnavailable)
}
