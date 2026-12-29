//go:build !unit && !integration

package main

import (
	"log/slog"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

const (
	settingURL = "OPENCPO_URL"
	settingKey = "OPENCPO_API_KEY"
	someKey    = "a key"
	noCSMS     = "http://127.0.0.1:1"
)

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, map[string]string{
		settingURL: noCSMS,
		settingKey: someKey,
	})
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	for _, values := range []map[string]string{
		{settingURL: "opencpo:8000", settingKey: someKey},
		{settingURL: noCSMS},
		{
			settingURL:               noCSMS,
			settingKey:               someKey,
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
