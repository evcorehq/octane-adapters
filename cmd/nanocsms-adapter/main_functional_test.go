//go:build !unit && !integration

package main

import (
	"log/slog"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

const (
	settingURL = "NANOCSMS_URL"
)

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, map[string]string{
		settingURL: "http://127.0.0.1:1",
	})
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	for _, values := range []map[string]string{
		{settingURL: "nano-csms:8080"},
		{
			settingURL:               "http://127.0.0.1:1",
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
