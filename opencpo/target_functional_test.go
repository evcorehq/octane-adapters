//go:build !unit && !integration

package opencpo_test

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
	"github.com/evcorehq/octaneadapters/opencpo"
)

const (
	stationID = "CP 1"
	oneTag    = "TAG/1"
	apiKey    = "a key"

	accepted    = "Accepted"
	blocked     = "Blocked"
	expired     = "Expired"
	invalid     = "Invalid"
	resetAction = "Reset"
	newLine     = "\n"
	softReset   = `{"type":"Soft"}`
	future      = "2099-01-01T10:00:00Z"
	longAgo     = "2020-01-01T00:00:00Z"

	postChargers = "POST /api/v1/chargers"
	oneCharger   = " /api/v1/chargers/CP%201"
	postAuth     = "POST /api/v1/auth"
	deleteAuth   = "DELETE /api/v1/auth/TAG%2F1"
	getTokens    = "GET /api/v1/tokens"      //nolint:gosec // a path
	putToken     = "PUT /api/v1/tokens/id-2" //nolint:gosec // a path

	none     = 0
	profile1 = 1

	wrongError = "%s: %v, want %v"
	wrongCalls = "%s:\n got %s\nwant %s"
)

// reply is one answer of the fake OpenCPO Core.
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
	if req.Header.Get("X-Api-Key") != apiKey {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	body, _ := io.ReadAll(req.Body)
	call := req.Method + " " + req.URL.EscapedPath()
	f.calls = append(f.calls, strings.TrimSpace(call+" "+string(body)))

	answer, found := f.replies[call]
	if !found {
		answer = reply{status: http.StatusOK, body: "{}"}
	}

	writer.WriteHeader(answer.status)
	_, _ = io.WriteString(writer, answer.body)
}

// start returns a Target for a fake OpenCPO Core with these replies.
func start(
	t *testing.T,
	replies map[string]reply,
) (*fakeCSMS, *opencpo.Target) {
	t.Helper()

	fake := &fakeCSMS{replies: replies, calls: nil}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := opencpo.New(opencpo.Config{
		HTTPClient: server.Client(), URL: server.URL + "/", APIKey: apiKey,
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

	for name, cfg := range map[string]opencpo.Config{
		"no scheme": {
			HTTPClient: http.DefaultClient, URL: "opencpo:8000", APIKey: apiKey,
		},
		"no key": {
			HTTPClient: http.DefaultClient, URL: "http://opencpo:8000",
			APIKey: "",
		},
	} {
		_, err := opencpo.New(cfg)
		if !errors.Is(err, opencpo.ErrConfig) {
			t.Errorf(wrongError, name, err, opencpo.ErrConfig)
		}
	}
}

func TestTarget_RegisterStation(t *testing.T) {
	t.Parallel()

	const created = postChargers + ` {"id":"CP 1","ocpp_version":"1.6"}`

	fake, target := start(t, nil)

	err := target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	if err != nil {
		t.Fatal(err)
	}

	checkCalls(t, "new station", fake, created)

	fake, target = start(t, map[string]reply{
		postChargers: {status: http.StatusConflict, body: ""},
	})

	err = target.RegisterStation(
		t.Context(), stationID, station(control.Version16))
	if err != nil {
		t.Fatal(err)
	}

	checkCalls(t, "known station", fake, created,
		"PUT"+oneCharger+` {"ocpp_version":"1.6"}`)
}

func TestTarget_RegisterStation_Errors(t *testing.T) {
	t.Parallel()

	password := "secret"
	secured := station(control.Version16)
	secured.SecurityProfile = profile1
	secured.BasicAuthPassword = &password

	for name, test := range map[string]struct {
		want    error
		id      string
		station control.Station
	}{
		"OCPP 2.1": {
			control.ErrNotSupported, stationID, station(control.Version21),
		},
		"password": {control.ErrNotSupported, stationID, secured},
		"slash": {
			control.ErrNotSupported, "CP/1", station(control.Version16),
		},
		"refused": {
			control.ErrCSMSRefused, stationID, station(control.Version201),
		},
	} {
		_, target := start(t, map[string]reply{
			postChargers: {status: http.StatusTooManyRequests, body: ""},
		})

		err := target.RegisterStation(t.Context(), test.id, test.station)
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

// tokenList has another token that the search finds too.
const tokenList = `{"tokens":[{"id":"id-1","uid":"TAG/11"},` +
	`{"id":"id-2","uid":"TAG/1"}]}`

func TestTarget_ProvisionIDToken(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		token          control.IDToken
		status, expiry string
	}{
		accepted: {
			idToken(t, accepted, ""), accepted, "9999-12-31T00:00:00Z",
		},
		blocked: {
			idToken(t, blocked, ""), blocked, "9999-12-31T00:00:00Z",
		},
		"date": {idToken(t, accepted, future), accepted, future},
		expired: {
			idToken(t, expired, ""), accepted, "2000-01-01T00:00:00Z",
		},
		"Expired with a date": {
			idToken(t, expired, longAgo), accepted, longAgo,
		},
	} {
		fake, target := start(t, map[string]reply{
			getTokens: {status: http.StatusOK, body: tokenList},
		})

		err := target.ProvisionIDToken(t.Context(), oneTag, test.token)
		if err != nil {
			t.Errorf(wrongError, name, err, nil)
		}

		checkCalls(t, name, fake,
			postAuth+` {"status":"`+test.status+`","token":"TAG/1"}`,
			getTokens, putToken+` {"valid_until":"`+test.expiry+`"}`)
	}
}

func TestTarget_ProvisionIDToken_Invalid(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusOK:                  nil,
		http.StatusNotFound:            nil,
		http.StatusInternalServerError: control.ErrCSMSRefused,
	} {
		fake, target := start(t, map[string]reply{
			deleteAuth: {status: status, body: ""},
		})

		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(t, invalid, ""))
		if !errors.Is(err, want) {
			t.Errorf(wrongError, http.StatusText(status), err, want)
		}

		checkCalls(t, invalid, fake, deleteAuth)
	}
}

func TestTarget_ProvisionIDToken_NotSupported(t *testing.T) {
	t.Parallel()

	typed, grouped := idToken(t, accepted, ""), idToken(t, accepted, "")
	typed.OCPPVersion = control.Version201
	typed.Type = "ISO14443"
	grouped.GroupID = "FAMILY"

	for name, token := range map[string]control.IDToken{
		"type":                  typed,
		"group":                 grouped,
		"status":                idToken(t, "ConcurrentTx", ""),
		"Accepted in the past":  idToken(t, accepted, longAgo),
		"Expired in the future": idToken(t, expired, future),
	} {
		fake, target := start(t, nil)

		err := target.ProvisionIDToken(t.Context(), oneTag, token)
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf(wrongError, name, err, control.ErrNotSupported)
		}

		checkCalls(t, name, fake)
	}
}

func TestTarget_ProvisionIDToken_Refused(t *testing.T) {
	t.Parallel()

	failed := reply{status: http.StatusInternalServerError, body: "failed"}
	listed := reply{status: http.StatusOK, body: tokenList}

	for name, replies := range map[string]map[string]reply{
		"store":     {postAuth: failed},
		"list":      {getTokens: failed},
		"no JSON":   {getTokens: {status: http.StatusOK, body: "<html>"}},
		"not there": {getTokens: {status: http.StatusOK, body: "{}"}},
		"expiry":    {getTokens: listed, putToken: failed},
	} {
		_, target := start(t, replies)

		err := target.ProvisionIDToken(
			t.Context(), oneTag, idToken(t, accepted, ""))
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf(wrongError, name, err, control.ErrCSMSRefused)
		}
	}
}

func TestTarget_SendCommand(t *testing.T) {
	t.Parallel()

	const (
		get  = "GET" + oneCharger
		post = "POST" + oneCharger + "/command"
	)

	known := reply{status: http.StatusOK, body: `{"ocpp_version":"1.6"}`}
	newer := reply{status: http.StatusOK, body: `{"ocpp_version":"2.0.1"}`}
	sent := post + ` {"action":"Reset","payload":` + softReset + `}`

	for name, test := range map[string]struct {
		want    error
		replies map[string]reply
		calls   []string
	}{
		"sent": {nil, map[string]reply{get: known}, []string{get, sent}},
		"unknown station": {
			control.ErrUnknownStation,
			map[string]reply{get: {status: http.StatusNotFound, body: ""}},
			[]string{get},
		},
		"no answer about the station": {
			control.ErrCSMSRefused,
			map[string]reply{get: {status: http.StatusBadGateway, body: ""}},
			[]string{get},
		},
		"OCPP 2.0.1": {
			control.ErrNotSupported,
			map[string]reply{get: newer},
			[]string{get},
		},
		"not connected": {
			control.ErrCSMSRefused,
			map[string]reply{
				get: known, post: {status: http.StatusBadRequest, body: ""},
			},
			[]string{get, sent},
		},
	} {
		fake, target := start(t, test.replies)

		err := target.SendCommand(t.Context(), stationID, resetAction,
			json.RawMessage(softReset))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}

		checkCalls(t, name, fake, test.calls...)
	}
}

func TestTarget_Unavailable(t *testing.T) {
	t.Parallel()

	target, err := opencpo.New(opencpo.Config{
		HTTPClient: http.DefaultClient, URL: "http://127.0.0.1:1",
		APIKey: apiKey,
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
