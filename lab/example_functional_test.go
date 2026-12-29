//go:build !unit && !integration

package lab_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/evcorehq/octaneadapters/lab"
)

// A CSMS asks whether a VAT number is valid.
func ExampleVATNumbers() {
	mux := http.NewServeMux()
	mux.Handle(lab.VATPath, lab.VATNumbers())

	request := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, lab.VATPath,
		strings.NewReader(`{"countryCode":"DE","vatNumber":"123456789"}`),
	)
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, request)

	var vat struct {
		Name  string `json:"name"`
		Valid bool   `json:"valid"`
	}

	err := json.NewDecoder(answer.Body).Decode(&vat)
	fmt.Println(vat.Name, vat.Valid, err)
	// Output: Example GmbH true <nil>
}

// A station uploads a log file. The server takes it only with the user and the
// password that it expects.
func ExampleNewLogServer() {
	server := lab.NewLogServer(url.UserPassword("station", "a password"))

	upload := func(password string) int {
		request := httptest.NewRequestWithContext(
			context.Background(), http.MethodPut, "/logs/cs001.log",
			strings.NewReader("the log of the station"),
		)
		request.SetBasicAuth("station", password)

		answer := httptest.NewRecorder()
		server.ServeHTTP(answer, request)

		return answer.Code
	}

	fmt.Println(upload("wrong"))
	fmt.Println(upload("a password"))
	// Output:
	// 401
	// 201
}
