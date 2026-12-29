//go:build !unit && !integration

package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	startTimeout = 5 * time.Second
	oneResult    = 1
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

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestRunServesAndStops(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string, oneResult)
	done := make(chan error, oneResult)
	logger := slog.New(slog.DiscardHandler)
	settings := env(map[string]string{
		settingAddress:        anyPort,
		"CONTROL_TOKEN":       secret,
		settingURL:            localURL,
		settingToken:          secret,
		settingBackendToken:   secret,
		settingBackendAddress: anyPort,
	})

	go func() {
		done <- run(ctx, settings, logger,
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
		err := run(t.Context(), env(values),
			slog.New(slog.DiscardHandler), nil)
		if err == nil {
			t.Errorf("run(%v) = nil, want an error", values)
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
