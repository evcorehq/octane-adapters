//go:build !unit && !integration

package eveys_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/eveys"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for the gateway of Eveys, and the backend that the
// gateway asks. A program passes the Target to control.Run and serves the
// backend on another address. Here a step blocks an id token, and then the
// gateway asks about it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := eveys.New(eveys.Config{
		HTTPClient:   client,
		CommandDone:  func(_, _ string, _ error) {},
		URL:          "http://localhost:8080",
		Token:        "the token of the REST API",
		BackendToken: "the token of the gateway",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	step := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
		strings.NewReader(`{"ocppVersion":"1.6","status":"Blocked"}`),
	)
	step.Header.Set("Authorization", "Bearer a secret token")

	answer := httptest.NewRecorder()
	control.NewHandler(target, "a secret token").ServeHTTP(answer, step)
	fmt.Println(answer.Code)

	question := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/api/eveys/authorize",
		strings.NewReader(`{"id_tag":"AABBCC","cp_id":"CP01"}`),
	)
	question.Header.Set("Authorization", "Bearer the token of the gateway")

	answer = httptest.NewRecorder()
	target.Backend().ServeHTTP(answer, question)
	fmt.Println(strings.Contains(answer.Body.String(), `"status":"Blocked"`))
	// Output:
	// 204
	// true
}
