//go:build !unit && !integration

package evtivity_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/evtivity"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for EVtivity. A program passes the Target to
// control.Run. This CSMS has no group of an id token, so the contract answers
// 501 to a token that has one, and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := evtivity.New(evtivity.Config{
		HTTPClient:  client,
		CommandDone: func(_, _ string, _ error) {},
		APIURL:      "http://api:7102",
		Email:       "operator@example.com",
		Password:    "a password",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut,
		"/v1/id-tokens/AABBCC",
		strings.NewReader(
			`{"ocppVersion":"1.6","status":"Accepted","parentIdTag":"FAMILY"}`),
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
