//go:build !unit && !integration

package evtivity_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/evtivity"
)

const (
	operator     = "operator@example.com"
	secret       = "operator-password"
	stationID    = "CP01"
	idToken      = "AABBCC"
	kindISO14443 = "ISO14443"
	reset        = "Reset"
	softReset    = `{"type":"Soft"}`
	noProfile    = 0
	none         = 0
	downgrade    = "SECURITY_PROFILE_DOWNGRADE"
	onboarded    = "accepted"
	protocol16   = "ocpp1.6"
	basicAuth    = 1
	expired      = "2020-01-01T00:00:00Z"

	statusAccepted = "Accepted"
	statusInvalid  = "Invalid"

	login        = "POST /v1/auth/login"
	listStations = "GET /v1/stations"
	// firstStation is the start of the list with one station.
	firstStation = `{"data":[{"id":"sta_1","stationId":"CP01",`
	postStation  = "POST /v1/stations"
	patchStation = "PATCH /v1/stations/sta_1"
	unblock      = "POST /v1/stations/sta_1/unblock"
	approve      = "POST /v1/stations/sta_1/approve"
	listTokens   = "GET /v1/tokens"          //nolint:gosec // a request
	postToken    = "POST /v1/tokens"         //nolint:gosec // a request
	patchToken   = "PATCH /v1/tokens/tok_1"  //nolint:gosec // a request
	patchToken2  = "PATCH /v1/tokens/tok_2"  //nolint:gosec // a request
	deleteToken  = "DELETE /v1/tokens/tok_1" //nolint:gosec // a request
	listDrivers  = "GET /v1/drivers"
	postDriver   = "POST /v1/drivers"
	reset16      = "POST /v1/ocpp/commands/v16/Reset"
	reset21      = "POST /v1/ocpp/commands/v21/Reset"

	setVariables   = "SetVariables"
	setVariables21 = "POST /v1/ocpp/commands/v21/SetVariables"

	session    = `{"token":"jwt"}`
	noRows     = `{"data":[],"total":0}`
	oneDriver  = `{"data":[{"id":"drv_1","email":"octane@example.com"}]}`
	storedRows = `{"data":[
		{"id":"tok_0","idToken":"XAABBCC","tokenType":"ISO14443"},
		{"id":"tok_1","idToken":"AABBCC","tokenType":"ISO14443"},
		{"id":"tok_2","idToken":"AABBCC","tokenType":"Central"}]}`
	created = `{"id":"tok_1"}`
	stored  = `{}`
)

// answer is one answer of the fake EVtivity.
type answer struct {
	body   string
	status int
}

func ok(body string) answer { return answer{body, http.StatusOK} }

func refusal(status int, code string) answer {
	return answer{`{"error":"no","code":"` + code + `"}`, status}
}

func stations(status, protocol string) answer {
	return ok(`{"data":[{"id":"sta_0","stationId":"CP011"},` +
		`{"id":"sta_1","stationId":"CP01","onboardingStatus":"` + status +
		`","ocppProtocol":"` + protocol + `"}]}`)
}

// fakeCSMS answers the requests that it knows, and keeps all of them.
type fakeCSMS struct {
	answers map[string]answer
	// refusals counts the requests that get SECURITY_PROFILE_DOWNGRADE before
	// the one in answers.
	refusals map[string]int
	bodies   map[string]string
	calls    []string
	mu       sync.Mutex
}

func (f *fakeCSMS) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	request := req.Method + " " + req.URL.EscapedPath()
	body, _ := io.ReadAll(req.Body)

	f.calls = append(f.calls, request)
	f.bodies[request] = string(body)

	reply, known := f.answers[request+"?page="+req.URL.Query().Get("page")]
	if !known {
		reply, known = f.answers[request]
	}

	if !known {
		reply = refusal(http.StatusNotImplemented, "UNEXPECTED")
	}

	if f.refusals[request] > none {
		f.refusals[request]--

		reply = refusal(http.StatusBadRequest, downgrade)
	}

	writer.WriteHeader(reply.status)
	_, _ = io.WriteString(writer, reply.body)
}

// body returns the last body of a request. It takes the lock, because a request
// whose context has ended can still be in the handler.
func (f *fakeCSMS) body(request string) string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.bodies[request]
}

func newTarget(
	t *testing.T,
	answers map[string]answer,
) (*evtivity.Target, *fakeCSMS) {
	t.Helper()

	csms := newFake(answers)
	server := httptest.NewServer(csms)
	t.Cleanup(server.Close)

	return targetAt(t, server.Client(), server.URL+"/"), csms
}

func newFake(answers map[string]answer) *fakeCSMS {
	if _, set := answers[login]; !set {
		answers[login] = ok(session)
	}

	return &fakeCSMS{
		answers: answers, refusals: map[string]int{},
		bodies: map[string]string{}, calls: nil,
		mu: sync.Mutex{},
	}
}

// targetAt takes the client of the test server. A test server that stops closes
// the connections of http.DefaultClient, also the ones of a parallel test.
func targetAt(
	t *testing.T,
	client *http.Client,
	address string,
) *evtivity.Target {
	t.Helper()

	target, err := evtivity.New(evtivity.Config{
		HTTPClient:  client,
		CommandDone: func(string, string, error) {},
		APIURL:      address, Email: operator, Password: secret,
	})
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func (f *fakeCSMS) check(t *testing.T, calls ...string) {
	t.Helper()

	want := append([]string{login}, calls...)
	if !slices.Equal(f.calls, want) {
		t.Errorf("requests:\n%s\nwant:\n%s",
			strings.Join(f.calls, "\n"), strings.Join(want, "\n"))
	}
}

func (f *fakeCSMS) checkBody(t *testing.T, request, want string) {
	t.Helper()

	if got := f.body(request); got != want {
		t.Errorf("%s: body = %s, want %s", request, got, want)
	}
}

func station(version string, profile int, password *string) control.Station {
	return control.Station{
		OCPPVersion: version, SecurityProfile: profile,
		BasicAuthPassword: password, SerialNumber: "", OrganizationName: "",
	}
}

func token(status, kind string) control.IDToken {
	version := control.Version16
	if kind != "" {
		version = control.Version21
	}

	return control.IDToken{
		OCPPVersion: version,
		Status:      status,
		ExpiryDate:  nil,
		Type:        kind,
		GroupID:     "",
		GroupType:   "",
		Account:     nil,
	}
}

func TestNewInvalid(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*evtivity.Config){
		"URL":         func(cfg *evtivity.Config) { cfg.APIURL = "api:7102" },
		"Password":    func(cfg *evtivity.Config) { cfg.Password = "" },
		"HTTPClient":  func(cfg *evtivity.Config) { cfg.HTTPClient = nil },
		"CommandDone": func(cfg *evtivity.Config) { cfg.CommandDone = nil },
	} {
		cfg := evtivity.Config{
			HTTPClient:  http.DefaultClient,
			CommandDone: func(string, string, error) {},
			APIURL:      "http://api:7102", Email: operator, Password: secret,
		}
		change(&cfg)

		_, err := evtivity.New(cfg)
		if !errors.Is(err, evtivity.ErrConfig) {
			t.Errorf(wrongError, name, err, evtivity.ErrConfig)
		}
	}
}

func TestRegisterStation(t *testing.T) {
	t.Parallel()

	exists := refusal(http.StatusConflict, "STATION_ID_EXISTS")

	for name, test := range map[string]struct {
		create answer
		status string
		calls  []string
	}{
		"new station": {ok(stored), onboarded, nil},
		"station that waits for an approval": {
			ok(stored), "pending", []string{approve},
		},
		"blocked station": {exists, "blocked", []string{unblock, approve}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			target, csms := newTarget(t, map[string]answer{
				postStation:  test.create,
				listStations: stations(test.status, protocol16),
				unblock:      ok(stored),
				approve:      refusal(http.StatusConflict, "NOT_PENDING"),
				patchStation: ok(stored),
			})

			err := target.RegisterStation(t.Context(), stationID,
				station(control.Version16, noProfile, nil))
			if err != nil {
				t.Fatal(err)
			}

			calls := append([]string{postStation, listStations}, test.calls...)
			csms.check(t, append(calls, patchStation)...)
			csms.checkBody(t, postStation,
				`{"ocppProtocol":"ocpp1.6","stationId":"CP01"}`)
			csms.checkBody(t, patchStation, `{"securityProfile":0}`)
		})
	}
}

// EVtivity can take a station for connected for a moment after it disconnected,
// and gives a connected station no lower security profile.
func TestRegisterStationDisconnecting(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		postStation:  ok(stored),
		listStations: stations(onboarded, protocol16),
		patchStation: ok(stored),
	})
	calls := []string{postStation, listStations, patchStation, patchStation}
	csms.refusals[patchStation]++

	err := target.RegisterStation(t.Context(), stationID,
		station(control.Version16, noProfile, nil))
	if err != nil {
		t.Fatal(err)
	}

	csms.check(t, calls...)
}

func TestRegisterStationStaysConnected(t *testing.T) {
	t.Parallel()

	target, _ := newTarget(t, map[string]answer{
		postStation:  ok(stored),
		listStations: stations(onboarded, protocol16),
		patchStation: refusal(http.StatusBadRequest, downgrade),
	})

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	err := target.RegisterStation(ctx, stationID,
		station(control.Version16, noProfile, nil))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf("RegisterStation() = %v, want ErrCSMSRefused", err)
	}
}

// OCPP 1.6 sends the bytes of the password, and the contract gives them in
// hexadecimal form. EVtivity stores text.
func TestRegisterStationPassword(t *testing.T) {
	t.Parallel()

	const text = "0123456789abcdef"

	for version, password := range map[string]string{
		control.Version16:  hex.EncodeToString([]byte(text)),
		control.Version201: text,
	} {
		target, csms := newTarget(t, map[string]answer{
			postStation:  ok(stored),
			listStations: stations(onboarded, "ocpp"+version),
			patchStation: ok(stored),
		})

		info := station(version, basicAuth, &password)
		info.SerialNumber = "SN1"

		err := target.RegisterStation(t.Context(), stationID, info)
		if err != nil {
			t.Fatal(err)
		}

		csms.checkBody(t, patchStation, `{"password":"`+text+
			`","securityProfile":1,"serialNumber":"SN1"}`)
	}
}

const (
	tokenStart = `{"concurrentSessionLimit":100,"driverId":"drv_1",` +
		`"expectedPrepaidBalanceCents":null,`
	tokenEnd = `"prepaidBalanceCents":null}`
)

func TestProvisionIDToken(t *testing.T) {
	t.Parallel()

	expiry, err := ocpp16types.NewDateTime(expired)
	if err != nil {
		t.Fatal(err)
	}

	dated := token("Expired", kindISO14443)
	dated.ExpiryDate = &expiry

	for name, test := range map[string]struct {
		token control.IDToken
		list  string
		body  string
		calls []string
	}{
		"new": {
			token(statusAccepted, ""), noRows,
			tokenStart + `"expiresAt":null,"isActive":true,` + tokenEnd,
			[]string{postToken, listDrivers, patchToken},
		},
		"blocked, all types": {
			token("Blocked", ""), storedRows,
			tokenStart + `"expiresAt":null,"isActive":false,` + tokenEnd,
			[]string{listDrivers, patchToken, patchToken2},
		},
		"expired, one type": {
			dated, storedRows,
			tokenStart + `"expiresAt":"` + expired +
				`","isActive":true,` + tokenEnd,
			[]string{listDrivers, patchToken},
		},
		"invalid": {
			token(statusInvalid, kindISO14443), storedRows, "",
			[]string{deleteToken},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			target, csms := newTarget(t, map[string]answer{
				listTokens: ok(test.list), postToken: ok(created),
				listDrivers: ok(oneDriver), patchToken: ok(stored),
				patchToken2: ok(stored),
				deleteToken: refusal(
					http.StatusNotFound, "TOKEN_NOT_FOUND"),
			})

			err := target.ProvisionIDToken(t.Context(), idToken, test.token)
			if err != nil {
				t.Fatal(err)
			}

			csms.check(t, append([]string{listTokens}, test.calls...)...)
			csms.checkBody(t, patchToken, test.body)
		})
	}
}

// An expired token without a date gets one in the past, and the first token
// makes the driver.
func TestProvisionIDTokenDefaults(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listTokens: ok(noRows), postToken: ok(created),
		listDrivers: ok(noRows), postDriver: ok(`{"id":"drv_2"}`),
		patchToken: ok(stored),
	})

	err := target.ProvisionIDToken(t.Context(), idToken, token("Expired", ""))
	if err != nil {
		t.Fatal(err)
	}

	csms.checkBody(t, postToken,
		`{"idToken":"AABBCC","tokenType":"ISO14443"}`)

	body := csms.body(patchToken)
	if !strings.Contains(body, `"driverId":"drv_2"`) ||
		strings.Contains(body, `"expiresAt":null`) {
		t.Errorf("body = %s, want the new driver and a date", body)
	}
}

func TestNotSupported(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{})
	ctx := t.Context()

	notHex := "not hexadecimal"
	group := token(statusAccepted, "")
	group.GroupID = "FAMILY01"

	for name, err := range map[string]error{
		"password": target.RegisterStation(ctx, stationID,
			station(control.Version16, basicAuth, &notHex)),
		"group": target.ProvisionIDToken(ctx, idToken, group),
		"status": target.ProvisionIDToken(
			ctx, idToken, token("ConcurrentTx", "")),
	} {
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s: error = %v, want ErrNotSupported", name, err)
		}
	}

	if csms.calls != nil {
		t.Errorf("requests = %v, want none", csms.calls)
	}
}

func TestSendCommand(t *testing.T) {
	t.Parallel()

	for protocol, request := range map[string]string{
		protocol16: reset16, "ocpp2.0.1": reset21, "ocpp2.1": reset21,
	} {
		target, csms := newTarget(t, map[string]answer{
			listStations: stations(onboarded, protocol),
			request:      ok(stored),
		})

		err := target.SendCommand(
			t.Context(), stationID, reset, json.RawMessage(softReset))
		if err != nil {
			t.Fatal(err)
		}

		csms.check(t, listStations, request)
		csms.checkBody(t, request, `{"stationId":"CP01","type":"Soft"}`)
	}
}

// EVtivity changes the password and the security profile through its own APIs.
func TestSendSecurityCommand(t *testing.T) {
	t.Parallel()

	const (
		//nolint:gosec // a path
		setPassword = "POST /v1/stations/sta_1/credentials"
		change      = "ChangeConfiguration"
	)

	online := ok(firstStation +
		`"ocppProtocol":"ocpp1.6","isOnline":true}]}`)

	for name, test := range map[string]struct {
		want          error
		payload       string
		request, body string
		list          answer
	}{
		"password": {
			nil, `{"key":"AuthorizationKey","value":"6162"}`,
			setPassword, `{"password":"ab"}`, online,
		},
		"security profile": {
			nil, `{"key":"SecurityProfile","value":"2"}`,
			patchStation, `{"securityProfile":2}`, online,
		},
		"other key": {
			nil, `{"key":"HeartbeatInterval","value":"60"}`,
			"POST /v1/ocpp/commands/v16/ChangeConfiguration",
			`{"key":"HeartbeatInterval","stationId":"CP01","value":"60"}`,
			online,
		},
		"not connected": {
			control.ErrCSMSRefused,
			`{"key":"SecurityProfile","value":"2"}`, "", "",
			stations(onboarded, protocol16),
		},
		"password in binary form": {
			control.ErrNotSupported,
			`{"key":"AuthorizationKey","value":"00ff"}`, "", "", online,
		},
		"password as text": {
			control.ErrNotSupported,
			`{"key":"AuthorizationKey","value":"text"}`, "", "", online,
		},
	} {
		target, csms := newTarget(t, map[string]answer{
			listStations: test.list, setPassword: ok(stored),
			patchStation: ok(stored), test.request: ok(stored),
		})

		err := target.SendCommand(
			t.Context(), stationID, change, json.RawMessage(test.payload))
		if !errors.Is(err, test.want) {
			t.Errorf("%s: error = %v, want %v", name, err, test.want)
		}

		csms.checkBody(t, test.request, test.body)
	}
}

// The password variable of OCPP 2.x goes to its own API. A request with more
// variables is a command.
func TestSendPasswordVariable(t *testing.T) {
	t.Parallel()

	const (
		password = `{"component":{"name":"SecurityCtrlr"},` +
			`"variable":{"name":"BasicAuthPassword"},"attributeValue":"ab"}`
		command = "POST /v1/ocpp/commands/v21/SetVariables"
		//nolint:gosec // a path
		setPassword = "POST /v1/stations/sta_1/credentials"
	)

	for variables, request := range map[string]string{
		password:                  setPassword,
		password + "," + password: command,
	} {
		target, csms := newTarget(t, map[string]answer{
			listStations: ok(firstStation +
				`"ocppProtocol":"ocpp2.1","isOnline":true}]}`),
			setPassword: ok(stored), command: ok(stored),
		})

		err := target.SendCommand(t.Context(), stationID, setVariables,
			json.RawMessage(`{"setVariableData":[`+variables+`]}`))
		if err != nil {
			t.Fatal(err)
		}

		csms.check(t, listStations, request)
	}
}

// EVtivity gives a list in pages.
func TestSendCommandSecondPage(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listStations + "?page=1": ok(`{"total":2,"data":[{"id":"sta_0",` +
			`"stationId":"CP011","ocppProtocol":"ocpp1.6"}]}`),
		listStations + "?page=2": ok(`{"total":2,"data":[{"id":"sta_1",` +
			`"stationId":"CP01","ocppProtocol":"ocpp1.6"}]}`),
		reset16: ok(stored),
	})

	err := target.SendCommand(
		t.Context(), stationID, reset, json.RawMessage(softReset))
	if err != nil {
		t.Fatal(err)
	}

	csms.check(t, listStations, listStations, reset16)
}

func TestSendCommandErrors(t *testing.T) {
	t.Parallel()

	known := stations(onboarded, protocol16)

	for name, test := range map[string]struct {
		want    error
		list    answer
		command answer
	}{
		"unknown station": {
			control.ErrUnknownStation, ok(noRows), ok(stored),
		},
		"station removed": {
			control.ErrUnknownStation, known,
			refusal(http.StatusNotFound, "STATION_NOT_FOUND"),
		},
		"not connected": {
			control.ErrCSMSRefused, known,
			answer{stored, http.StatusAccepted},
		},
		"wrong payload": {
			control.ErrCSMSRefused, known,
			refusal(http.StatusBadRequest, "INVALID_PAYLOAD"),
		},
		"password inside another command": {
			control.ErrNotSupported, known, refusal(http.StatusBadRequest,
				"STATION_CREDENTIALS_ROUTE_REQUIRED"),
		},
		"other version": {
			control.ErrNotSupported, known,
			refusal(http.StatusBadRequest, "OCPP_VERSION_MISMATCH"),
		},
	} {
		target, _ := newTarget(t, map[string]answer{
			listStations: test.list, reset16: test.command,
		})

		err := target.SendCommand(
			t.Context(), stationID, reset, json.RawMessage(softReset))
		if !errors.Is(err, test.want) {
			t.Errorf("%s: error = %v, want %v", name, err, test.want)
		}
	}
}

// The access token ends after an hour: the adapter signs in once more.
func TestSignInAgain(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listStations: refusal(http.StatusUnauthorized, "UNAUTHORIZED"),
	})

	err := target.SendCommand(
		t.Context(), stationID, reset, json.RawMessage(softReset))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf("error = %v, want ErrCSMSRefused", err)
	}

	csms.check(t, listStations, login, listStations)
	csms.checkBody(t, login,
		`{"email":"`+operator+`","password":"`+secret+`"}`)
}

// Requests at the same time share one sign-in.
func TestSignInOnce(t *testing.T) {
	t.Parallel()

	const requests = 8

	target, csms := newTarget(t, map[string]answer{
		listTokens: ok(noRows),
	})

	var group sync.WaitGroup

	for range requests {
		group.Go(func() {
			err := target.ProvisionIDToken(
				t.Context(), idToken, token(statusInvalid, ""))
			if err != nil {
				t.Error(err)
			}
		})
	}

	group.Wait()
	csms.check(t, slices.Repeat([]string{listTokens}, requests)...)
}

func TestSignInFails(t *testing.T) {
	t.Parallel()

	for name, reply := range map[string]answer{
		"refused":     refusal(http.StatusUnauthorized, "INVALID"),
		"no token":    ok(stored),
		"not JSON":    ok("<html>"),
		"plain error": {"bad gateway", http.StatusBadGateway},
	} {
		target, csms := newTarget(t, map[string]answer{login: reply})

		err := target.ProvisionIDToken(
			t.Context(), idToken, token(statusInvalid, ""))
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf("%s: error = %v, want ErrCSMSRefused", name, err)
		}

		csms.check(t)
	}
}

// Each step of an operation reports the refusal of EVtivity.
func TestRefusedSteps(t *testing.T) {
	t.Parallel()

	answers := map[string]answer{
		postStation: ok(stored), unblock: ok(stored), approve: ok(stored),
		listStations: stations("blocked", protocol16),
		patchStation: ok(stored), listTokens: ok(noRows),
		postToken: ok(created), listDrivers: ok(noRows),
		postDriver: ok(`{"id":"drv_1"}`), patchToken: ok(stored),
	}

	for request := range answers {
		refused := maps.Clone(answers)
		refused[request] = refusal(http.StatusForbidden, "FORBIDDEN")
		target, _ := newTarget(t, refused)

		err := errors.Join(
			target.RegisterStation(t.Context(), stationID,
				station(control.Version16, noProfile, nil)),
			target.ProvisionIDToken(
				t.Context(), idToken, token(statusAccepted, "")),
		)
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf("%s: error = %v, want ErrCSMSRefused", request, err)
		}
	}
}

func TestCSMSUnavailable(t *testing.T) {
	t.Parallel()

	target := targetAt(t, http.DefaultClient, "http://127.0.0.1:1")

	err := target.RegisterStation(t.Context(), stationID,
		station(control.Version16, noProfile, nil))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf("error = %v, want ErrCSMSUnavailable", err)
	}
}

// The API for the password has no place for the other fields of a variable.
func TestSendPasswordVariableFields(t *testing.T) {
	t.Parallel()

	const (
		//nolint:gosec // a path
		setPassword = "POST /v1/stations/sta_1/credentials"
		variable    = `{"setVariableData":[{"attributeValue":"ab",` +
			`"component":{"name":"SecurityCtrlr"%s},` +
			`"variable":{"name":"BasicAuthPassword"}%s}]}`
	)

	for name, test := range map[string]struct {
		want                 error
		component, attribute string
	}{
		"no type":   {nil, "", ""},
		"actual":    {nil, "", `,"attributeType":"Actual"`},
		"target":    {control.ErrNotSupported, "", `,"attributeType":"Target"`},
		"component": {control.ErrNotSupported, `,"instance":"X"`, ""},
	} {
		target, csms := newTarget(t, map[string]answer{
			listStations: ok(firstStation +
				`"ocppProtocol":"ocpp2.0.1","isOnline":true}]}`),
			setPassword: ok(stored),
		})

		err := target.SendCommand(t.Context(), stationID, setVariables,
			json.RawMessage(
				fmt.Sprintf(variable, test.component, test.attribute)))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}

		if test.want != nil {
			csms.check(t, listStations)

			continue
		}

		csms.check(t, listStations, setPassword)
		csms.checkBody(t, setPassword, `{"password":"ab"}`)
	}
}

// The fields of another variable are a matter for the station.
func TestSendOtherVariable(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listStations: ok(firstStation +
			`"ocppProtocol":"ocpp2.0.1","isOnline":true}]}`),
		setVariables21: ok(stored),
	})

	err := target.SendCommand(t.Context(), stationID, setVariables,
		json.RawMessage(`{"setVariableData":[{"attributeValue":7,
			"attributeType":42,"component":{"name":"AlignedDataCtrlr"},
			"variable":{"name":"Interval"}}]}`))
	if err != nil {
		t.Fatal(err)
	}

	csms.check(t, listStations, setVariables21)
}
