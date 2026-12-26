//go:build !unit && !integration

package control_test

import (
	"net/http"
	"testing"

	"github.com/evcorehq/octane-adapters/control"
)

// FuzzHandler sends any body to each request that decodes one. The handler
// never panics, and it calls the Target exactly when it accepts the body.
func FuzzHandler(f *testing.F) {
	for _, seed := range []string{
		bodyStation, bodyAccepted, object, bodyScan, `{"provide":true}`,
		`{"ocppVersion":"2.1","securityProfile":4}`,
		`{"status":"Accepted","type":"Central","groupId":"G","account":{}}`,
		`{"status":"Accepted","expiryDate":"2026-01-01T00:00:00Z"}`,
		`{"status":"ConcurrentTx"}`, `{} {}`, `null`, `[]`, ``,
	} {
		f.Add(seed)
	}

	requests := []struct{ method, path string }{
		{http.MethodPut, pathStation},
		{http.MethodPut, pathBoot},
		{http.MethodPut, pathToken},
		{http.MethodPost, pathCommands + actionResetTo},
		{http.MethodPut, pathLimit},
		{http.MethodPut, pathProfiles},
		{http.MethodPost, pathPayments},
		{http.MethodPost, pathScans},
	}

	f.Fuzz(func(t *testing.T, body string) {
		for _, req := range requests {
			target := newFakeTarget(nil)
			got := serve(t, control.NewHandler(target, ""),
				req.method, req.path, body)

			want, known := callsByStatus()[got.code]
			if !known || len(target.calls) != want {
				t.Errorf("%s: status = %d with %d calls, want %d",
					req.path, got.code, len(target.calls), want)
			}
		}
	})
}

// callsByStatus gives the calls of the Target for each answer to a body.
func callsByStatus() map[int]int {
	return map[int]int{
		http.StatusNoContent:      wantOneCall,
		http.StatusAccepted:       wantOneCall,
		http.StatusBadRequest:     noCalls,
		http.StatusNotImplemented: noCalls,
	}
}
