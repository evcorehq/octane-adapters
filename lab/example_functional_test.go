//go:build !unit && !integration

package lab_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/evcorehq/octane-adapters/lab"
)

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
