//go:build !unit && !integration

package codetics_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/codetics"
	"github.com/evcorehq/octaneadapters/control"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for Codetics OCPP. A program passes the Target to
// control.Run. This CSMS has no API to choose whether an EV gets a charging
// profile for its needs, so the contract answers 501 there and sends no request
// to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := codetics.New(codetics.Config{
		HTTPClient:  client,
		CommandDone: func(_, _ string, _ error) {},
		APIURL:      "http://codetics:8080",
		APIToken:    "",
		CostMode:    "Central",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut,
		"/v1/stations/CS001/charging-profiles",
		strings.NewReader(`{"provide":false}`),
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
