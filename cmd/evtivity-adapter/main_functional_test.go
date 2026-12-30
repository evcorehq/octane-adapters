//go:build !unit && !integration

package main

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	startTimeout = 5 * time.Second
	oneResult    = 1
	unreachable  = "http://127.0.0.1:1"

	settingURL      = "EVTIVITY_API_URL"
	settingEmail    = "EVTIVITY_EMAIL"
	settingPassword = "EVTIVITY_PASSWORD" //nolint:gosec // a name
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// settings are good settings, with others.
func settings(others map[string]string) map[string]string {
	values := map[string]string{
		"CONTROL_LISTEN_ADDRESS": "127.0.0.1:0",
		"CONTROL_TOKEN":          "secret",
		settingURL:               unreachable,
		settingEmail:             "operator@example.com",
		settingPassword:          "password",
	}
	maps.Copy(values, others)

	return values
}

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string, oneResult)
	done := make(chan error, oneResult)
	logger := slog.New(slog.DiscardHandler)

	go func() {
		done <- run(ctx, env(settings(nil)), logger,
			func(address string) { ready <- address })
	}()

	var addr string

	select {
	case addr = <-ready:
	case <-time.After(startTimeout):
		t.Fatal("run did not start")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut,
		"http://"+addr+"/v1/stations/CP01",
		strings.NewReader(`{"ocppVersion":"1.6"}`))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 without the token", resp.StatusCode)
	}

	cancel()

	err = <-done
	if err != nil {
		t.Fatalf("run = %v, want nil after cancel", err)
	}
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
		err := run(ctx, env(settings(change)), slog.New(slog.DiscardHandler),
			func(string) {})

		cancel()

		if err == nil {
			t.Errorf("run with %v = nil, want an error", change)
		}
	}
}

func TestLogCommand(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	logCommand(slog.New(slog.NewTextHandler(&logged, nil)))(
		"CP01", "Reset", context.DeadlineExceeded)

	const want = `station=CP01 action=Reset error="context deadline exceeded"`
	if !strings.Contains(logged.String(), want) {
		t.Errorf("log = %s, want %s", logged.String(), want)
	}
}
