//go:build !unit && !integration

package testutil_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

func TestClient(t *testing.T) {
	t.Parallel()

	for _, body := range []string{"", "text"} {
		got := "no request"
		client := testutil.Client(http.HandlerFunc(
			func(writer http.ResponseWriter, req *http.Request) {
				received, _ := io.ReadAll(req.Body)
				got = string(received)

				writer.WriteHeader(http.StatusAccepted)
			}))

		status := put(t, client, body)
		if got != body || status != http.StatusAccepted {
			t.Errorf("body = %q, status = %d, want %q and 202",
				got, status, body)
		}
	}
}

// put sends the body and returns the status. An empty body is nil.
func put(t *testing.T, client *http.Client, body string) int {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodPut, testutil.CSMSURL, reader)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	return resp.StatusCode
}

func TestClient_Cancelled(t *testing.T) {
	t.Parallel()

	client := testutil.Client(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {
			t.Error("the handler got a request that was cancelled")
		}))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, testutil.CSMSURL, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want %v", err, context.Canceled)
	}
}
