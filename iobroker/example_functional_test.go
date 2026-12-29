//go:build !unit && !integration

package iobroker_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/iobroker"
)

const (
	// timeout bounds each request to ioBroker.
	timeout = time.Minute
	// stateWait stays below the 10 seconds that Octane gives a control call.
	stateWait = 8 * time.Second
)

// Serve the control contract for ioBroker.ocpp. A program passes the Target to
// control.Run. ioBroker.ocpp accepts each id token, so the contract answers 501
// to one that it must block, and sends no request to ioBroker.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := iobroker.New(iobroker.Config{
		HTTPClient: client,
		URL:        "http://localhost:8087",
		Instance:   "ocpp.0",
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
