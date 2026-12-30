//go:build !unit && !integration

package control_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
)

// allValid names every version.
const allValid = only16 + " " + both2

func allVersions() []string {
	return []string{only16, control.Version201, only21}
}

// wantValid checks that a request reaches the target if it is valid in the
// version, and that the handler refuses it otherwise.
func wantValid(
	t *testing.T, validIn, version, method, path, body string,
) answer {
	t.Helper()

	target := newFakeTarget(nil)
	got := serve(t, control.NewHandler(target, ""), method, path, body)

	valid, calls := strings.Contains(validIn, version), noCalls
	if valid {
		calls = wantOneCall
	}

	refused := got.code == http.StatusBadRequest
	if refused == valid || len(target.calls) != calls {
		t.Errorf("%s %s: status %d with %d calls, want valid = %t",
			path, body, got.code, len(target.calls), valid)
	}

	return got
}

// Each version of OCPP has its own messages of the CSMS. The handler refuses a
// command that the version in the request does not have.
func TestCommandFollowsItsVersion(t *testing.T) {
	t.Parallel()

	for action, validIn := range map[string]string{
		"Reset":                  allValid,
		"ChangeConfiguration":    only16,
		"RemoteStartTransaction": only16,
		"ExtendedTriggerMessage": only16,
		"SetVariables":           both2,
		"GetBaseReport":          both2,
		"SetDefaultTariff":       only21,
		"BootNotification":       noVersion,
	} {
		for _, version := range allVersions() {
			wantValid(t, validIn, version, http.MethodPost,
				pathCommands+action+"?ocppVersion="+version, bodyEmpty)
		}
	}
}

// A command names its version, and one that the contract knows.
func TestCommandVersion(t *testing.T) {
	t.Parallel()

	for query, want := range map[string]int{
		"":                 http.StatusBadRequest,
		"?ocppVersion=":    http.StatusBadRequest,
		"?ocppVersion=2.0": http.StatusNotImplemented,
	} {
		target := newFakeTarget(nil)

		got := serve(t, control.NewHandler(target, ""), http.MethodPost,
			pathCommands+actionResetTo+query, bodyEmpty)
		if got.code != want || len(target.calls) != noCalls {
			t.Errorf("%q: status %d with %d calls, want %d with none",
				query, got.code, len(target.calls), want)
		}
	}
}

// The password of OCPP 1.6 is 16 to 20 bytes in hexadecimal digits (Security
// Whitepaper, A00.FR.205). The one of OCPP 2.x is a passwordString of 16 to 64
// characters (Part 2, A00.FR.205).
func TestPasswordFollowsItsVersion(t *testing.T) {
	t.Parallel()

	const (
		secret = "SECRET"
		digit  = "0"
		text15 = "123456789abcdef"
		text16 = digit + text15
		text32 = text16 + text16
		text40 = text32 + "ABCDEF01"
		text64 = text32 + text32
	)

	for text, validIn := range map[string]string{
		text15:                  noVersion,
		text16:                  both2,
		text16 + text15:         both2,
		text32:                  allValid,
		text32 + digit:          both2,
		text40:                  allValid,
		text40 + digit:          both2,
		text40 + digit + digit:  both2,
		text64:                  both2,
		text64 + digit:          noVersion,
		"*-_=:+|@.0123456789":   both2,
		secret + " 0123456789":  noVersion,
		secret + "/0123456789":  noVersion,
		secret + "é0123456789a": noVersion,
		"":                      noVersion,
	} {
		for _, version := range allVersions() {
			got := wantValid(
				t,
				validIn,
				version,
				http.MethodPut,
				pathStation,
				`{"ocppVersion":"`+version+
					`","securityProfile":1,"basicAuthPassword":"`+text+jsonEnd,
			)
			if strings.Contains(got.Message, secret) {
				t.Errorf("the message has the password: %s", got.Message)
			}
		}
	}
}
