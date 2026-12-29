//go:build !unit && !integration

package savekar_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/savekar"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for the CSMS. A program passes the Target to
// control.Run. The CSMS has only OCPP 1.6, so the contract answers 501 to a
// station of OCPP 2.0.1 and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := savekar.New(savekar.Config{
		HTTPClient: client,
		URL:        "http://localhost:3000",
		Email:      "operator@example.com",
		Password:   "the password of the operator",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/stations/CS001",
		strings.NewReader(`{"ocppVersion":"2.0.1"}`),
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
