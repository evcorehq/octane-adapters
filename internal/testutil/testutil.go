// Package testutil has what the tests of the programs in cmd and of the
// adapters share.
package testutil

import (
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
)

// Run is the function run of a program in cmd.
type Run func(
	ctx context.Context,
	getenv func(string) string,
	logger *slog.Logger,
	ready func(address string),
) error

// Env returns a getenv for the values.
func Env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// CheckServesAndStops runs a program with the settings. It checks that the
// program serves the control contract with a token, and that it stops without
// an error when its context ends.
func CheckServesAndStops(t *testing.T, run Run, settings map[string]string) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	values := map[string]string{
		"CONTROL_LISTEN_ADDRESS": "127.0.0.1:0", "CONTROL_TOKEN": "secret",
	}
	maps.Copy(values, settings)

	ready := make(chan string, oneResult)
	done := make(chan error, oneResult)

	go func() {
		done <- run(ctx, Env(values), slog.New(slog.DiscardHandler),
			func(address string) { ready <- address })
	}()

	select {
	case address := <-ready:
		checkNeedsToken(t, address)
	case err := <-done:
		t.Fatalf("run = %v, want a program that serves", err)
	case <-time.After(startTimeout):
		t.Fatal("run did not start")
	}

	cancel()

	err := <-done
	if err != nil {
		t.Fatalf("run = %v, want nil after cancel", err)
	}
}

// checkNeedsToken checks that a request without the token is refused.
func checkNeedsToken(t *testing.T, address string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
		"http://"+address+"/v1/stations/CP01",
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
}
