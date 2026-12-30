//go:build !unit && !integration

package main

import (
	"log/slog"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	testutil.CheckServesAndStops(t, run, nil)
}

func TestRunBadSettings(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	bad := []map[string]string{
		{"CITRINEOS_TENANT_ID": "one"},
		{"CITRINEOS_TENANT_ID": "0"},
		{"CONTROL_LISTEN_ADDRESS": "127.0.0.1:-1"},
	}

	for _, values := range bad {
		err := run(t.Context(), testutil.Env(values), logger, nil)
		if err == nil {
			t.Errorf("run(%v) = nil, want an error", values)
		}
	}
}
