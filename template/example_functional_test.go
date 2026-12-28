//go:build !unit && !integration

package template_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octane-adapters/control"
	"github.com/evcorehq/octane-adapters/template"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for your CSMS. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := template.New(template.Config{
		HTTPClient:  client,
		CommandDone: func(_, _ string, _ error) {},
		APIURL:      "http://localhost:8080",
		APIKey:      "",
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
