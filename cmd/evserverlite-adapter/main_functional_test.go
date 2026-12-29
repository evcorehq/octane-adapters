//go:build !unit && !integration

package main

import (
	"log/slog"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

const (
	settingURL      = "EVSERVERLITE_URL"
	settingEmail    = "EVSERVERLITE_EMAIL"
	settingPassword = "EVSERVERLITE_PASSWORD" //nolint:gosec // only its name
	secret          = "secret"
	noCSMS          = "http://127.0.0.1:1"
)

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, map[string]string{
		settingURL:      noCSMS,
		settingEmail:    "a@example.com",
		settingPassword: secret,
	})
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	for _, values := range []map[string]string{
		{settingURL: noCSMS},
		{
			settingURL:               noCSMS,
			settingEmail:             "a@example.com",
			settingPassword:          secret,
			"CONTROL_LISTEN_ADDRESS": "127.0.0.1:-1",
		},
	} {
		err := run(t.Context(), testutil.Env(values),
			slog.New(slog.DiscardHandler), nil)
		if err == nil {
			t.Errorf("run(%v) = nil, want an error", values)
		}
	}
}
