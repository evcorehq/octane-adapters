//go:build !unit && !integration

package lab_test

import (
	"net/http"
	"testing"

	"github.com/evcorehq/octaneadapters/lab"
)

// checkFuzz fails unless handler accepts the body or refuses it.
func checkFuzz(t *testing.T, handler http.Handler, path, body string) {
	t.Helper()

	status, _ := call(t, handler, http.MethodPost, path, "", body)
	if status != http.StatusOK && status != http.StatusBadRequest {
		t.Errorf("status = %d, want 200 or 400", status)
	}
}

func FuzzContractPool(f *testing.F) {
	for _, seed := range []string{
		`{"exiRequest":"gJgC","iso15118SchemaVersion":"urn:x"}`,
		`{"exiRequest":"?"}`, `{"exiRequest":1}`, `{}`, `[]`, ``,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, body string) {
		checkFuzz(t, newIssued(t).contracts.Provider(), lab.PoolPath, body)
	})
}

func FuzzVATNumbers(f *testing.F) {
	for _, seed := range []string{
		`{"countryCode":"DE","vatNumber":"123456789"}`,
		`{"countryCode":1}`, `{}`, `[]`, `?`, ``,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, body string) {
		checkFuzz(t, lab.VATNumbers(), lab.VATPath, body)
	})
}
