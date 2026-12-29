//go:build !unit && !integration

package dallmann_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/dallmann"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for OCPP.Core. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := dallmann.New(dallmann.Config{
		HTTPClient:    client,
		CommandDone:   func(_, _ string, _ error) {},
		ServerURL:     "http://localhost:8081",
		APIKey:        "a key",
		ManagementURL: "http://localhost:8082",
		User:          "admin",
		Password:      "a password",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost,
		"/v1/stations/CS001/qr-code-scans",
		strings.NewReader(`{"evseId":1}`),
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
