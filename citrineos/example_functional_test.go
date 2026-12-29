//go:build !unit && !integration

package citrineos_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/citrineos"
	"github.com/evcorehq/octaneadapters/control"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// tenant is the default tenant of CitrineOS.
const tenant = 1

// Serve the control contract for CitrineOS. A program passes the Target to
// control.Run. This CSMS has no API for the charging profiles of a station that
// asks for them, so the contract answers 501 there and sends no request to it.
func ExampleNew() {
	client := new(http.Client)
	client.Timeout = timeout

	target, err := citrineos.New(citrineos.Config{
		HTTPClient:         client,
		Now:                time.Now,
		APIURL:             "http://citrine:8080",
		GraphQLURL:         "http://graphql-engine:8080/v1/graphql",
		GraphQLAdminSecret: "",
		TenantID:           tenant,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	handler := control.NewHandler(target, "a secret token")

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPut,
		"/v1/stations/CS001/charging-profiles",
		strings.NewReader(`{"provide":true}`),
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
