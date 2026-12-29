//go:build !unit && !integration

package chargerocpp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/chargerocpp"
	"github.com/evcorehq/octaneadapters/control"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for Charger-OCPP. A program passes the Target to
// control.Run. The CSMS has no id tokens that expire, so the contract answers
// 501 for an Expired one, and sends nothing to the CSMS.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := chargerocpp.New(chargerocpp.Config{
		HTTPClient:  client,
		CommandDone: func(_, _ string, _ error) {},
		URL:         "http://localhost:9100",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
		strings.NewReader(`{"status":"Expired"}`),
	)
	request.Header.Set("Authorization", "Bearer a secret token")

	answer := httptest.NewRecorder()
	handler.ServeHTTP(answer, request)
	fmt.Println(answer.Code)
	// Output: 501
}
