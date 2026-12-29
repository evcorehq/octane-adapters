//go:build !unit && !integration

package nanocsms_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/nanocsms"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for nano-csms. A program passes the Target to
// control.Run. nano-csms accepts each id token, so the contract answers 501 for
// a Blocked one.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := nanocsms.New(nanocsms.Config{
		HTTPClient:  client,
		CommandDone: func(_, _ string, _ error) {},
		URL:         "http://localhost:8080",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	for _, status := range []string{"Accepted", "Blocked"} {
		request := httptest.NewRequestWithContext(
			context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
			strings.NewReader(
				`{"ocppVersion":"1.6","status":"`+status+`"}`),
		)
		request.Header.Set("Authorization", "Bearer a secret token")

		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, request)
		fmt.Println(status, answer.Code)
	}
	// Output:
	// Accepted 204
	// Blocked 501
}
