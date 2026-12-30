//go:build !unit && !integration

package testutil_test

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

func TestNewServer(t *testing.T) {
	t.Parallel()

	server := testutil.NewServer(t, http.HandlerFunc(
		func(writer http.ResponseWriter, req *http.Request) {
			_, _ = io.Copy(writer, req.Body)
		}))

	const sent = "a body"

	resp, err := post(t, server.Client(), server.URL, sent)
	if err != nil {
		t.Fatal(err)
	}

	got, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if err != nil || string(got) != sent {
		t.Errorf("answer = %q, %v, want %q", got, err, sent)
	}

	resp, err = post(t, server.Client(), "http://127.0.0.1:2", sent)
	if err == nil {
		_ = resp.Body.Close()

		t.Error("the client reached another address")
	}

	server.Close()

	resp, err = post(t, server.Client(), server.URL, sent)
	if err == nil {
		_ = resp.Body.Close()
	}

	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("after Close: error = %v, want %v", err, net.ErrClosed)
	}
}

func post(
	t *testing.T, client *http.Client, address, body string,
) (*http.Response, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	return client.Do(req) //nolint:wrapcheck // the test checks this error
}
