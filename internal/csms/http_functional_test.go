//go:build !unit && !integration

package csms_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

func TestExchange(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/cut" {
				// The connection ends before the whole answer.
				writer.Header().Set("Content-Length", "9")
			}

			writer.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(writer, "text")
		}))
	t.Cleanup(server.Close)

	for address, want := range map[string]error{
		server.URL:           nil,
		server.URL + "/cut":  control.ErrCSMSUnavailable,
		"http://127.0.0.1:1": control.ErrCSMSUnavailable,
	} {
		_, err := exchange(t, address)
		if !errors.Is(err, want) {
			t.Errorf("%s: error = %v, want %v", address, err, want)
		}
	}

	got, _ := exchange(t, server.URL)
	if got.Status != http.StatusConflict || string(got.Body) != "text" {
		t.Errorf("answer = %d %s, want 409 text", got.Status, got.Body)
	}
}

func exchange(t *testing.T, address string) (csms.Answer, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	return csms.Exchange(http.DefaultClient, req)
}

func TestLogCommand(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	csms.LogCommand(slog.New(slog.NewTextHandler(&logged, nil)))(
		"CP01", "Reset", context.DeadlineExceeded)

	const want = `station=CP01 action=Reset error="context deadline exceeded"`
	if !strings.Contains(logged.String(), want) {
		t.Errorf("log = %s, want %s", logged.String(), want)
	}
}
