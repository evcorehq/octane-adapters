//go:build !unit && !integration

package main

import (
	"log/slog"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

const (
	settingURL   = "EVEYS_URL"
	settingToken = "EVEYS_TOKEN"

	settingBackendToken   = "EVEYS_BACKEND_TOKEN" //nolint:gosec // a name
	settingBackendAddress = "EVEYS_BACKEND_LISTEN_ADDRESS"
	anyPort               = "127.0.0.1:0"
	badPort               = "127.0.0.1:-1"
	settingAddress        = "CONTROL_LISTEN_ADDRESS"
	localURL              = "http://127.0.0.1:1"
	secret                = "secret"
)

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, map[string]string{
		settingURL:            localURL,
		settingToken:          secret,
		settingBackendToken:   secret,
		settingBackendAddress: anyPort,
	})
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	for _, values := range []map[string]string{
		{settingURL: localURL},
		{
			settingURL: localURL, settingToken: secret,
			settingBackendToken: secret, settingBackendAddress: badPort,
		},
		{
			settingURL: localURL, settingToken: secret,
			settingBackendToken: secret, settingBackendAddress: anyPort,
			settingAddress: badPort,
		},
	} {
		err := run(t.Context(), testutil.Env(values),
			slog.New(slog.DiscardHandler), nil)
		if err == nil {
			t.Errorf("run(%v) = nil, want an error", values)
		}
	}
}
