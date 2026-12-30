//go:build !unit && !integration

package control_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

// myCSMS sends commands, and supports nothing else.
type myCSMS struct {
	control.Unsupported
}

// SendCommand would call the API of the CSMS here.
func (myCSMS) SendCommand(
	_ context.Context, stationID, action string, payload json.RawMessage,
) error {
	fmt.Println(stationID, action, string(payload))

	return nil
}

// An adapter embeds Unsupported and writes the methods that its CSMS has an
// API for. A program passes such a Target to Run.
func Example() {
	ctx := context.Background()
	target := myCSMS{Unsupported: control.Unsupported{}}
	handler := control.NewHandler(target, "")

	for _, req := range []*http.Request{
		httptest.NewRequestWithContext(ctx, http.MethodPost,
			"/v1/stations/CP01/commands/Reset?ocppVersion=1.6",
			strings.NewReader(`{"type":"Soft"}`)),
		httptest.NewRequestWithContext(ctx, http.MethodPut,
			"/v1/id-tokens/AABBCC",
			strings.NewReader(`{"ocppVersion":"1.6","status":"Accepted"}`)),
	} {
		answer := httptest.NewRecorder()
		handler.ServeHTTP(answer, req)
		fmt.Println(answer.Code)
	}
	// Output:
	// CP01 Reset {"type":"Soft"}
	// 202
	// 501
}
