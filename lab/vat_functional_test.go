//go:build !unit && !integration

package lab_test

import (
	"net/http"
	"testing"

	"github.com/evcorehq/octaneadapters/lab"
)

func TestVATNumbers(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		body, want string
		status     int
	}{
		"known": {
			`{"countryCode":"DE","vatNumber":"123456789"}`,
			`{"countryCode":"DE","vatNumber":"123456789",` +
				`"name":"Example GmbH",` +
				`"address":"Example Street 1\n10115 Berlin","valid":true}` +
				"\n",
			http.StatusOK,
		},
		"unknown": {
			`{"countryCode":"12","vatNumber":"3456789"}`,
			`{"countryCode":"12","vatNumber":"3456789",` +
				`"name":"---","address":"---","valid":false}` + "\n",
			http.StatusOK,
		},
		"broken": {"?", "read the VAT number\n", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			status, got := call(t, lab.VATNumbers(),
				http.MethodPost, lab.VATPath, "", test.body)
			if status != test.status || got != test.want {
				t.Errorf("status %d, body %q, want %d, %q",
					status, got, test.status, test.want)
			}
		})
	}
}
