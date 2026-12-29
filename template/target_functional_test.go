//go:build !unit && !integration

package template_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/template"
)

const (
	apiKey    = "key"
	noProfile = 0
	stationID = "CP 01"
	idToken   = "AA/BB"
	accepted  = "Accepted"
	password  = "secret"
	reset     = "Reset"
	softReset = `{"type":"Soft"}`
)

// fakeCSMS answers each request with status and keeps the last one.
type fakeCSMS struct {
	request, body, auth string
	status              int
}

func (f *fakeCSMS) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	f.request = req.Method + " " + req.URL.EscapedPath()
	f.body = string(body)
	f.auth = req.Header.Get("Authorization")

	writer.WriteHeader(f.status)
}

func newTarget(t *testing.T, csms *fakeCSMS) *template.Target {
	t.Helper()

	server := httptest.NewServer(csms)
	t.Cleanup(server.Close)

	target, err := template.New(template.Config{
		HTTPClient:  server.Client(),
		CommandDone: func(string, string, error) {},
		APIURL:      server.URL + "/",
		APIKey:      apiKey,
	})
	if err != nil {
		t.Fatal(err)
	}

	return target
}

func station(password *string) control.Station {
	return control.Station{
		OCPPVersion: control.Version16, SecurityProfile: noProfile,
		BasicAuthPassword: password, SerialNumber: "", OrganizationName: "",
	}
}

func token(group string) control.IDToken {
	expiry, _ := ocpp16types.NewDateTime("2030-01-01T00:00:00Z")

	return control.IDToken{
		OCPPVersion: control.Version16,
		Status:      accepted,
		ExpiryDate:  &expiry,
		Type:        "",
		GroupID:     group,
		GroupType:   "",
		Account:     nil,
	}
}

func TestRequests(t *testing.T) {
	t.Parallel()

	csms := &fakeCSMS{
		request: "", body: "", auth: "", status: http.StatusOK,
	}
	target := newTarget(t, csms)
	ctx := t.Context()

	for _, test := range []struct {
		call          func() error
		request, body string
	}{
		{
			func() error {
				return target.RegisterStation(ctx, stationID, station(nil))
			},
			"PUT /stations/CP%2001", `{"ocppVersion":"1.6"}`,
		},
		{
			func() error {
				return target.ProvisionIDToken(ctx, idToken, token(""))
			},
			"PUT /tokens/AA%2FBB",
			`{"expiryDate":"2030-01-01T00:00:00Z","ocppVersion":"1.6",` +
				`"status":"Accepted","type":""}`,
		},
		{
			func() error {
				return target.SendCommand(
					ctx, stationID, reset, json.RawMessage(softReset))
			},
			"POST /stations/CP%2001/commands/Reset", softReset,
		},
	} {
		err := test.call()
		if err != nil || csms.request != test.request ||
			csms.body != test.body || csms.auth != "Bearer "+apiKey {
			t.Errorf("error %v, request %+v; want %s %s",
				err, csms, test.request, test.body)
		}
	}
}

// A field that the CSMS cannot store is refused, not ignored.
func TestNotSupported(t *testing.T) {
	t.Parallel()

	csms := &fakeCSMS{
		request: "", body: "", auth: "", status: http.StatusOK,
	}
	target := newTarget(t, csms)
	secret := password
	serial, organization := station(nil), station(nil)
	serial.SerialNumber = "1"
	organization.OrganizationName = "EVcore"

	for name, err := range map[string]error{
		"password": target.RegisterStation(
			t.Context(), stationID, station(&secret)),
		"serial number": target.RegisterStation(
			t.Context(), stationID, serial),
		"organization": target.RegisterStation(
			t.Context(), stationID, organization),
		"group": target.ProvisionIDToken(t.Context(), idToken, token("G")),
	} {
		if !errors.Is(err, control.ErrNotSupported) || csms.request != "" {
			t.Errorf("%s: error = %v, request %q; want ErrNotSupported "+
				"and no request", name, err, csms.request)
		}
	}
}

func TestAnswersOfTheCSMS(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusNotFound:   control.ErrUnknownStation,
		http.StatusBadRequest: control.ErrCSMSRefused,
	} {
		target := newTarget(t, &fakeCSMS{
			request: "", body: "", auth: "", status: status,
		})

		err := target.SendCommand(
			t.Context(), stationID, reset, json.RawMessage(softReset))
		if !errors.Is(err, want) {
			t.Errorf("status %d: error = %v, want %v", status, err, want)
		}
	}
}

func TestCSMSUnavailable(t *testing.T) {
	t.Parallel()

	target, err := template.New(template.Config{
		HTTPClient:  http.DefaultClient,
		CommandDone: func(string, string, error) {},
		APIURL:      "http://127.0.0.1:1",
		APIKey:      apiKey,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = target.RegisterStation(t.Context(), stationID, station(nil))
	if !errors.Is(err, control.ErrCSMSUnavailable) {
		t.Errorf("error = %v, want ErrCSMSUnavailable", err)
	}
}

func TestNewInvalid(t *testing.T) {
	t.Parallel()

	done := func(string, string, error) {}

	for name, cfg := range map[string]template.Config{
		"no absolute URL": {
			HTTPClient: http.DefaultClient, CommandDone: done, APIURL: "csms",
			APIKey: "",
		},
		"no HTTPClient": {
			HTTPClient: nil, CommandDone: done, APIURL: "http://csms",
			APIKey: "",
		},
		"no CommandDone": {
			HTTPClient: http.DefaultClient, CommandDone: nil,
			APIURL: "http://csms", APIKey: "",
		},
	} {
		_, err := template.New(cfg)
		if !errors.Is(err, template.ErrConfig) {
			t.Errorf("%s: New = %v, want ErrConfig", name, err)
		}
	}
}
