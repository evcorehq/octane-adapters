//go:build !unit && !integration

package opencpo_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/opencpo"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for OpenCPO Core. A program passes the Target to
// control.Run. OpenCPO Core has no OCPP 2.1, so the contract answers 501 there
// and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := opencpo.New(opencpo.Config{
		HTTPClient: client,
		URL:        "http://localhost:8000",
		APIKey:     "a management key",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/stations/CS001",
		strings.NewReader(`{"ocppVersion":"2.1"}`),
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
