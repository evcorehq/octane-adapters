//go:build !unit && !integration

package control_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	runTimeout = 5 * time.Second
	oneResult  = 1
)

func settings(address string) func(string) string {
	return func(name string) string {
		return map[string]string{
			"CONTROL_LISTEN_ADDRESS": address,
			"CONTROL_TOKEN":          bearerToken,
		}[name]
	}
}

// put registers a station at address with the bearer token.
func put(t *testing.T, address, token string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
		"http://"+address+pathStation, strings.NewReader(bodyStation))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set(headerAuth, "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	return resp.StatusCode
}

// Run serves on the address and with the token of the settings, logs each
// request without the token, and stops when the context ends.
func TestRun(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var logged bytes.Buffer

	ready := make(chan string, oneResult)
	done := make(chan error, oneResult)

	go func() {
		done <- control.Run(ctx, newFakeTarget(nil), control.RunOptions{
			Getenv: settings("127.0.0.1:0"),
			Logger: slog.New(slog.NewTextHandler(&logged, nil)),
			Ready:  func(address string) { ready <- address },
		})
	}()

	var address string

	select {
	case address = <-ready:
	case err := <-done:
		t.Fatalf("Run stopped: %v", err)
	case <-time.After(runTimeout):
		t.Fatal("Run did not start")
	}

	if got := put(t, address, "wrong"); got != http.StatusUnauthorized {
		t.Errorf("wrong token: status = %d, want 401", got)
	}

	if got := put(t, address, bearerToken); got != http.StatusNoContent {
		t.Errorf(want204, got)
	}

	cancel()

	err := <-done
	if err != nil {
		t.Errorf("Run = %v, want nil after cancel", err)
	}

	log := logged.String()
	if !strings.Contains(log, "path="+pathStation+" status=204") ||
		strings.Contains(log, bearerToken) {
		t.Errorf("log = %s, want the request without the token", log)
	}
}

func TestRunCannotListen(t *testing.T) {
	t.Parallel()

	err := control.Run(t.Context(), control.Unsupported{}, control.RunOptions{
		Getenv: settings("127.0.0.1:-1"),
		Logger: slog.New(slog.DiscardHandler),
		Ready:  nil,
	})
	if err == nil {
		t.Error("Run = nil, want an error")
	}
}

// oldRequests are the operations that every version of OCPP has.
func oldRequests() []driverRequest {
	request := func(method, path, body string) driverRequest {
		return driverRequest{
			method: method, path: path, body: body,
			want: "", payload: "", status: http.StatusNotImplemented,
		}
	}

	return []driverRequest{
		request(http.MethodPut, pathStation, bodyStation),
		request(http.MethodPut, pathBoot, bodyAccepted),
		request(http.MethodPut, pathToken, bodyIDTag),
		request(http.MethodPost, pathCommands+actionResetTo+query16, bodyScan),
	}
}

// Unsupported answers 501 to every operation of the contract.
func TestUnsupported(t *testing.T) {
	t.Parallel()

	handler := control.NewHandler(control.Unsupported{}, "")

	for _, req := range append(driverRequests(), oldRequests()...) {
		got := serve(t, handler, req.method, req.path, req.body)
		if got.code != http.StatusNotImplemented ||
			got.Error != codeNoSupport {
			t.Errorf("%s: got %d %q, want 501 not_supported",
				req.path, got.code, got.Error)
		}
	}
}
