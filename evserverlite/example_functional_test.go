//go:build !unit && !integration

package evserverlite_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/evserverlite"
)

// timeout bounds each request to the server.
const timeout = time.Minute

// Serve the control contract for EV Supervision Lite. A program passes the
// Target to control.Run. The server makes the password of a station itself, so
// the contract answers 501 to a station that has one, and sends no request to
// the server.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := evserverlite.New(evserverlite.Config{
		HTTPClient: client,
		URL:        "http://localhost:8080",
		Tenant:     "codetics",
		Email:      "admin@example.com",
		Password:   "the password",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/stations/CP01",
		strings.NewReader(`{"ocppVersion":"1.6","securityProfile":1,`+
			`"basicAuthPassword":"30313233343536373839616263646566"}`),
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
