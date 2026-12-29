//go:build !unit && !integration

package homeassistant_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/homeassistant"
)

const (
	// timeout bounds each request to Home Assistant.
	timeout = time.Minute
	// stateWait stays below the 10 seconds that Octane gives a control call.
	stateWait = 6 * time.Second
)

// Serve the control contract for Home Assistant. A program passes the Target to
// control.Run. Home Assistant has no API for id tokens, so the contract answers
// 501 to one that it must block, and sends no request to Home Assistant.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := homeassistant.New(homeassistant.Config{
		HTTPClient: client,
		Logger:     slog.Default(),
		URL:        "http://localhost:8123",
		Token:      "secret",
		StateWait:  stateWait,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/id-tokens/TAG1",
		strings.NewReader(`{"status":"Blocked"}`),
	)
	request.Header.Set("Authorization", "Bearer a secret token")

	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, request)
	fmt.Println(answer.Code, strings.Contains(
		answer.Body.String(), "not_supported",
	))
	// Output:
	// 501 true
}
