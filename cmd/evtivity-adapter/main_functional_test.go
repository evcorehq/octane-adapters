//go:build !unit && !integration

package main

import (
	"context"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

const (
	unreachable = "http://127.0.0.1:1"

	settingURL      = "EVTIVITY_API_URL"
	settingEmail    = "EVTIVITY_EMAIL"
	settingPassword = "EVTIVITY_PASSWORD" //nolint:gosec // a name
)

// settings are good settings, with others.
func settings(others map[string]string) map[string]string {
	values := map[string]string{
		"CONTROL_LISTEN_ADDRESS": "127.0.0.1:0",
		settingURL:               unreachable,
		settingEmail:             "operator@example.com",
		settingPassword:          "password",
	}
	maps.Copy(values, others)

	return values
}

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, settings(nil))
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	for _, change := range []map[string]string{
		{settingPassword: ""},
		{"CONTROL_LISTEN_ADDRESS": "127.0.0.1:-1"},
		// A CA is a certificate and a key.
		{"EVTIVITY_CA_CERT_FILE": "missing.pem"},
		{"EVTIVITY_CA_KEY_FILE": "missing.pem"},
	} {
		// A run with good settings goes on until its context ends.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		err := run(
			ctx,
			testutil.Env(settings(change)),
			slog.New(slog.DiscardHandler),
			func(string) {},
		)

		cancel()

		if err == nil {
			t.Errorf("run with %v = nil, want an error", change)
		}
	}
}
