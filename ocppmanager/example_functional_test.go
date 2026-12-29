//go:build !unit && !integration

package ocppmanager_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/ocppmanager"
)

// timeout bounds each request to OCPP Manager.
const timeout = time.Minute

// Serve the control contract for OCPP Manager. A program passes the Target to
// control.Run. OCPP Manager has no Expired id token, so the contract answers
// 501 to one, and sends no request to OCPP Manager.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := ocppmanager.New(ocppmanager.Config{
		HTTPClient: client,
		Logger:     slog.New(slog.DiscardHandler),
		URL:        "http://localhost:3000",
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut, "/v1/id-tokens/TAG1",
		strings.NewReader(`{"status":"Expired"}`),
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
