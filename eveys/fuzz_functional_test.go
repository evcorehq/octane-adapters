//go:build !unit && !integration

package eveys_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/evcorehq/octaneadapters/internal/testutil"
)

// FuzzCommandAnswer gives the adapter any answer of the gateway to a command.
// An answer with the status 200 is never an error.
func FuzzCommandAnswer(f *testing.F) {
	for _, seed := range []string{
		`{"status":"Accepted"}`, `{"status":1}`, `{}`, `[]`, `?`, ``,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, answer string) {
		client := testutil.Client(gateway(
			func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(writer, answer)
			}))
		target := targetAt(t, client, testutil.CSMSURL, noCommand(t))

		err := target.SendCommand(t.Context(), stationID, resetAction,
			json.RawMessage(softReset))
		if err != nil {
			t.Error(err)
		}
	})
}
