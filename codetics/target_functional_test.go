//go:build !unit && !integration

package codetics_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/codetics"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	apiToken  = "api-token"
	stationID = "CP 01"
	idToken   = "AA/BB"
	accepted  = "Accepted"
	reset     = "Reset"
	softReset = `{"type":"Soft"}`
	oneCost   = `{"maxCost":10}`
	noMembers = `{}`
	localCost = `{"cost_mode":"Local"}`
	central   = "Central"

	noProfile      = 0
	profile2       = 2
	oneResult      = 1
	first          = 0
	oneMinute      = 60
	waitForCommand = 10 * time.Second

	stationURL      = "/api/v1/stations/CP%2001"
	patchStation    = "PATCH " + stationURL + " "
	postReset       = "POST " + stationURL + "/ocpp/Reset"
	sentReset       = postReset + " " + softReset
	deleteStation   = "DELETE " + stationURL + " "
	setPassword     = "PUT " + stationURL + "/password "
	listRunning     = "GET " + stationURL + "/transactions?active=true&limit=1 "
	storeToken      = "PUT /api/v1/id-tokens " //nolint:gosec // a path
	acceptedStation = `{"ocpp_identity":"CP 01","name":"CP 01",` +
		`"boot_policy":"Accepted","cost_mode":"Central",` +
		`"allowed_versions":["1.6"],"security_profile":0}`
)

// fakeCSMS keeps each request as "METHOD address body".
type fakeCSMS struct {
	// answers holds the status of a request, by "METHOD address". A request
	// that is not in it gets 200.
	answers map[string]int
	// running is the list of running transactions.
	running string
	// hold delays the answer of each command until it is closed.
	hold     chan struct{}
	requests []string
	auth     string
	mu       sync.Mutex
}

func (f *fakeCSMS) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	if f.hold != nil {
		<-f.hold
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	body, _ := io.ReadAll(req.Body)
	request := req.Method + " " + req.URL.RequestURI()
	f.requests = append(f.requests, request+" "+string(body))
	f.auth = req.Header.Get("Authorization")

	status, ok := f.answers[request]
	if !ok {
		status = http.StatusOK
	}

	writer.WriteHeader(status)

	if req.Method == http.MethodGet {
		_, _ = io.WriteString(writer, f.running)
	}
}

func newTarget(
	t *testing.T,
	csms *fakeCSMS,
	change func(*codetics.Config),
) *codetics.Target {
	t.Helper()

	server := httptest.NewServer(csms)
	t.Cleanup(server.Close)

	return targetAt(t, server.Client(), server.URL+"/", change)
}

func targetAt(
	t *testing.T,
	client *http.Client,
	address string,
	change func(*codetics.Config),
) *codetics.Target {
	t.Helper()

	cfg := codetics.Config{
		HTTPClient:  client,
		CommandDone: func(string, string, error) {},
		APIURL:      address,
		APIToken:    apiToken,
		CostMode:    "",
	}
	if change != nil {
		change(&cfg)
	}

	target, err := codetics.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func station(version string, profile int, password *string) control.Station {
	return control.Station{
		OCPPVersion: version, SecurityProfile: profile,
		BasicAuthPassword: password, SerialNumber: "", OrganizationName: "",
	}
}

func token(status, account string) control.IDToken {
	result := control.IDToken{
		OCPPVersion: control.Version16,
		Status:      status,
		ExpiryDate:  nil,
		Type:        "",
		GroupID:     "",
		GroupType:   "",
		Account:     nil,
	}
	if account != "" {
		result.OCPPVersion = control.Version21
		result.Type = "ISO14443"
		result.Account = json.RawMessage(account)
	}

	return result
}

func fullToken(t *testing.T) control.IDToken {
	t.Helper()

	expiry, err := ocpp16types.NewDateTime("2030-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}

	result := token(accepted, "")
	result.ExpiryDate = &expiry
	result.GroupID = "FAMILY"

	return result
}

// request is a step, and the requests that it sends to the CSMS.
type request struct {
	call func(*codetics.Target) error
	want []string
}

func (r request) check(t *testing.T) {
	t.Helper()

	csms := new(fakeCSMS)

	err := r.call(newTarget(t, csms, nil))
	if err != nil || !slices.Equal(csms.requests, r.want) {
		t.Errorf("error %v, requests %q, want %q",
			err, csms.requests, r.want)
	}

	if csms.auth != "Bearer "+apiToken {
		t.Errorf("Authorization = %q", csms.auth)
	}
}

func checkRequests(t *testing.T, tests map[string]request) {
	t.Helper()

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.check(t)
		})
	}
}

func TestStationRequests(t *testing.T) {
	t.Parallel()

	hexPassword, textPassword := "00ff", "secret"

	checkRequests(t, map[string]request{
		"station": {
			func(target *codetics.Target) error {
				return target.RegisterStation(t.Context(), stationID,
					station(control.Version16, noProfile, nil))
			},
			[]string{
				patchStation + acceptedStation,
				setPassword + noMembers,
			},
		},
		"password of OCPP 1.6": {
			func(target *codetics.Target) error {
				return target.RegisterStation(t.Context(), stationID,
					station(control.Version16, noProfile, &hexPassword))
			},
			[]string{
				patchStation + acceptedStation,
				setPassword + `{"password_hex":"00ff"}`,
			},
		},
		"password of OCPP 2.1": {
			func(target *codetics.Target) error {
				return target.RegisterStation(t.Context(), stationID,
					station(control.Version21, profile2, &textPassword))
			},
			[]string{
				patchStation + `{"ocpp_identity":"CP 01",` +
					`"name":"CP 01","boot_policy":"Accepted",` +
					`"cost_mode":"Central","allowed_versions":["2.1"],` +
					`"security_profile":2}`,
				setPassword + `{"password":"secret"}`,
				putTariff, addTariff,
			},
		},
	})
}

// These requests have a part that Codetics OCPP has no place for, or need a
// setting of the station.
func TestStationSettings(t *testing.T) {
	t.Parallel()

	checkRequests(t, map[string]request{
		"boot answer": {
			func(target *codetics.Target) error {
				return target.SetBootNotification(t.Context(), stationID,
					control.BootNotification{Status: "Pending", Interval: nil})
			},
			[]string{patchStation + `{"boot_policy":"Pending"}`},
		},
		"station with a client certificate": {
			func(target *codetics.Target) error {
				named := station(control.Version16, noProfile, nil)
				named.SerialNumber = "SN"
				named.OrganizationName = "CPO"

				return target.RegisterStation(t.Context(), stationID, named)
			},
			[]string{
				patchStation + acceptedStation,
				setPassword + noMembers,
			},
		},
		"tariff that the station calculates": {
			func(target *codetics.Target) error {
				return target.SendCommand(t.Context(), stationID,
					"SetDefaultTariff", json.RawMessage(noMembers))
			},
			[]string{
				patchStation + localCost,
				"POST " + stationURL + "/ocpp/SetDefaultTariff " + noMembers,
			},
		},
	})
}

func TestTokenRequests(t *testing.T) {
	t.Parallel()

	checkRequests(t, map[string]request{
		"token": {
			func(target *codetics.Target) error {
				return target.ProvisionIDToken(
					t.Context(), idToken, fullToken(t))
			},
			[]string{storeToken + `{"id_token":"AA/BB","token_type":"*",` +
				`"status":"Accepted","expires_at":"2030-01-01T00:00:00Z",` +
				`"group_id":"FAMILY"}`},
		},
		"empty prepaid card": {
			func(target *codetics.Target) error {
				return target.ProvisionIDToken(t.Context(), idToken,
					token(accepted, `{"balance":0}`))
			},
			[]string{storeToken + `{"id_token":"AA/BB",` +
				`"token_type":"ISO14443","status":"Accepted",` +
				`"prepaid_balance":0}`},
		},
		"tariff of a driver": {
			func(target *codetics.Target) error {
				return target.ProvisionIDToken(t.Context(), idToken,
					token(accepted,
						`{"tariff":{"tariffId":"day/1","currency":"EUR"}}`))
			},
			[]string{
				`PUT /api/v1/tariffs/day%2F1 ` +
					`{"tariffId":"day/1","currency":"EUR"}`,
				storeToken + `{"id_token":"AA/BB","token_type":"ISO14443",` +
					`"status":"Accepted","tariff_id":"day/1"}`,
			},
		},
	})
}

// The first registration of a station creates it.
func TestRegisterNewStation(t *testing.T) {
	t.Parallel()

	csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
		answers: map[string]int{"PATCH " + stationURL: http.StatusNotFound},
	}
	target := newTarget(t, csms, func(cfg *codetics.Config) {
		cfg.APIToken = ""
		cfg.CostMode = central
	})

	err := target.RegisterStation(t.Context(), stationID,
		station(control.Version201, noProfile, nil))
	if err != nil {
		t.Fatal(err)
	}

	const body = `{"ocpp_identity":"CP 01","name":"CP 01",` +
		`"boot_policy":"Accepted","cost_mode":"Central",` +
		`"allowed_versions":["2.0.1"],"security_profile":0}`

	want := []string{
		patchStation + body,
		"POST /api/v1/stations " + body,
		setPassword + noMembers,
		putTariff, addTariff,
	}
	if !slices.Equal(csms.requests, want) || csms.auth != "" {
		t.Errorf("requests %q, want %q; Authorization %q",
			csms.requests, want, csms.auth)
	}
}

// The CSMS keeps the settings that a command changed, so the next registration
// deletes the station, once.
func TestRegisterAfterNewSettings(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusNoContent:           nil,
		http.StatusNotFound:            nil,
		http.StatusInternalServerError: control.ErrCSMSRefused,
	} {
		csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
			answers: map[string]int{"DELETE " + stationURL: status},
		}
		target := newTarget(t, csms, nil)

		_ = target.SendCommand(t.Context(), stationID,
			"SetNetworkProfile", json.RawMessage(noMembers))
		csms.requests = nil

		err := target.RegisterStation(t.Context(), stationID,
			station(control.Version16, noProfile, nil))
		if !errors.Is(err, want) || csms.requests[first] != deleteStation {
			t.Errorf("status %d: error = %v, want %v; requests %q",
				status, err, want, csms.requests)
		}

		csms.requests = nil

		_ = target.RegisterStation(t.Context(), stationID,
			station(control.Version16, noProfile, nil))
		if (csms.requests[first] == deleteStation) != (want != nil) {
			t.Errorf("status %d: requests %q the second time",
				status, csms.requests)
		}
	}
}

func TestLimitTransaction(t *testing.T) {
	t.Parallel()

	for running, want := range map[string]string{
		`[]`: "PUT " + stationURL + `/transaction-limits ` +
			`{"max_cost":10}`,
		`[{"id":7}]`: `PUT /api/v1/transactions/7/limits {"max_cost":10}`,
	} {
		csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
			running: running,
		}

		err := newTarget(t, csms, nil).LimitTransaction(
			t.Context(), stationID, json.RawMessage(oneCost))
		if err != nil ||
			!slices.Equal(csms.requests, []string{listRunning, want}) {
			t.Errorf("%s: error %v, requests %q, want %q",
				running, err, csms.requests, want)
		}
	}
}

// An answer that is no list of transactions gives an error.
func TestLimitTransactionErrors(t *testing.T) {
	t.Parallel()

	for running, want := range map[string]struct {
		err    error
		status int
	}{
		`<html>`: {control.ErrCSMSRefused, http.StatusOK},
		``:       {control.ErrUnknownStation, http.StatusNotFound},
	} {
		csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
			running: running,
			answers: map[string]int{
				"GET " + stationURL +
					"/transactions?active=true&limit=1": want.status,
			},
		}

		err := newTarget(t, csms, nil).LimitTransaction(
			t.Context(), stationID, json.RawMessage(oneCost))
		if !errors.Is(err, want.err) {
			t.Errorf("%q: error = %v, want %v", running, err, want.err)
		}
	}
}

// Each of these steps has a field that the CSMS has no place for, so the
// adapter sends nothing.
func TestNotSupported(t *testing.T) {
	t.Parallel()

	csms := new(fakeCSMS)
	target := newTarget(t, csms, nil)
	ctx := t.Context()

	for name, err := range map[string]error{
		"status": target.ProvisionIDToken(ctx, idToken, token("NoCredit", "")),
		"energy transfer": target.ProvisionIDToken(ctx, idToken,
			token(accepted, `{"energyTransfer":["AC_single_phase"]}`)),
		"tariff without an id": target.ProvisionIDToken(ctx, idToken,
			token(accepted, `{"tariff":{"currency":"EUR"}}`)),
		"unknown limit": target.LimitTransaction(ctx, stationID,
			json.RawMessage(`{"maxDistance":1}`)),
		"charging profiles": target.ProvideChargingProfiles(
			ctx, stationID, false),
	} {
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s: error = %v, want ErrNotSupported", name, err)
		}
	}

	if csms.requests != nil {
		t.Errorf("requests = %q, want none", csms.requests)
	}
}

// The CSMS answers 502 and 504 for a command that it sent.
func TestAnswersOfTheCSMS(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusOK:             nil,
		http.StatusNotFound:       control.ErrUnknownStation,
		http.StatusBadRequest:     control.ErrCSMSRefused,
		http.StatusConflict:       control.ErrCSMSRefused,
		http.StatusBadGateway:     nil,
		http.StatusGatewayTimeout: nil,
	} {
		csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
			answers: map[string]int{
				postReset: status,
			},
		}

		err := newTarget(t, csms, nil).SendCommand(
			t.Context(), stationID, reset, json.RawMessage(softReset))
		if !errors.Is(err, want) ||
			!slices.Equal(
				csms.requests,
				[]string{sentReset},
			) {
			t.Errorf("status %d: error = %v, want %v; requests %q",
				status, err, want, csms.requests)
		}
	}
}

// The same status is an error for a request about the CSMS itself.
func TestSettingsNotStored(t *testing.T) {
	t.Parallel()

	csms := new(fakeCSMS)
	csms.answers = map[string]int{
		"PATCH " + stationURL: http.StatusBadGateway,
	}

	err := newTarget(t, csms, nil).RegisterStation(t.Context(), stationID,
		station(control.Version21, noProfile, nil))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf("error = %v, want ErrCSMSRefused", err)
	}
}

// A command goes on after SendCommand returned, and CommandDone gets its
// outcome.
func TestCommandInBackground(t *testing.T) {
	t.Parallel()

	csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
		hold: make(chan struct{}),
		answers: map[string]int{
			postReset: http.StatusConflict,
		},
	}
	done := make(chan error, oneResult)
	target := newTarget(t, csms, func(cfg *codetics.Config) {
		cfg.CommandDone = func(_, _ string, err error) { done <- err }
	})

	err := target.SendCommand(
		t.Context(), stationID, reset, json.RawMessage(softReset))
	if err != nil {
		t.Errorf("SendCommand = %v, want nil before the answer", err)
	}

	close(csms.hold)

	select {
	case err = <-done:
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf("outcome = %v, want ErrCSMSRefused", err)
		}
	case <-time.After(waitForCommand):
		t.Fatal("CommandDone got no outcome")
	}
}

func TestCSMSUnavailable(t *testing.T) {
	t.Parallel()

	target := newTarget(t, new(fakeCSMS), func(cfg *codetics.Config) {
		cfg.APIURL = "http://127.0.0.1:1"
	})

	err := target.RegisterStation(t.Context(), stationID,
		station(control.Version16, noProfile, nil))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf("error = %v, want ErrCSMSUnavailable", err)
	}
}

func TestNewInvalid(t *testing.T) {
	t.Parallel()

	done := func(string, string, error) {}

	for name, cfg := range map[string]codetics.Config{
		"no absolute URL": {
			HTTPClient: http.DefaultClient, CommandDone: done, APIURL: "csms",
			APIToken: "", CostMode: "",
		},
		"no HTTPClient": {
			HTTPClient: nil, CommandDone: done, APIURL: "http://csms",
			APIToken: "", CostMode: "",
		},
		"no CommandDone": {
			HTTPClient: http.DefaultClient, CommandDone: nil,
			APIURL: "http://csms", APIToken: "", CostMode: "",
		},
	} {
		_, err := codetics.New(cfg)
		if !errors.Is(err, codetics.ErrConfig) {
			t.Errorf("%s: New = %v, want ErrConfig", name, err)
		}
	}
}

// A station without the tariff would get no cost.
func TestRegisterStationWithoutTariff(t *testing.T) {
	t.Parallel()

	for _, request := range []string{putTariff, addTariff} {
		route, _, _ := strings.Cut(request, " {")
		csms := &fakeCSMS{ //nolint:exhaustruct_v5 // no request yet
			answers: map[string]int{route: http.StatusConflict},
		}

		err := newTarget(t, csms, nil).RegisterStation(t.Context(), stationID,
			station(control.Version21, noProfile, nil))
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf("%s: error = %v, want ErrCSMSRefused", route, err)
		}
	}
}

// Codetics OCPP sends each group with the type Central (src/ocpp/v201.rs and
// src/ocpp/v21.rs of its release 1.0.0).
func TestGroupType(t *testing.T) {
	t.Parallel()

	for groupType, want := range map[string]error{
		central: nil, "Local": control.ErrNotSupported,
	} {
		grouped := token(accepted, "")
		grouped.GroupID, grouped.GroupType = "FAMILY", groupType

		csms := &fakeCSMS{} //nolint:exhaustruct_v5 // no request yet

		err := newTarget(t, csms, nil).ProvisionIDToken(
			t.Context(), idToken, grouped)
		if !errors.Is(err, want) {
			t.Errorf("%s: error = %v, want %v", groupType, err, want)
		}
	}
}
