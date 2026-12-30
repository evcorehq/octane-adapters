//go:build !unit && !integration

package control_test

import (
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
)

// The versions in which an id token is valid.
const (
	noVersion = ""
	only16    = control.Version16
	only21    = control.Version21
	both2     = control.Version201 + " " + control.Version21
)

const (
	// max201 and max21 are the longest id tokens of OCPP 2.0.1 (Part 2, section
	// 2.28) and OCPP 2.1 (Part 2, section 2.61).
	max201 = 36
	max21  = 255
	// tooMany is the first length that a limit does not allow.
	tooMany = 1

	letter = "A"
	quote  = `"`

	accepted     = "Accepted"
	noCredit     = "NoCredit"
	concurrentTx = "ConcurrentTx"

	// central is the start of the members of an id token of OCPP 2.x.
	typeCentral = "Central"
	central     = `,"type":"Central"`
	card        = "AABBCCDD"
	dated       = `,"expiryDate":"2030-01-02T03:04:05`
)

// tokenCase is an id token, with the members after its version and its status.
type tokenCase struct{ idToken, members, validIn string }

// typeCases are about the member type: OCPP 2.0.1 Part 2, section 3.43, and
// OCPP 2.1 Part 2, section 2.61.
func typeCases() map[string]tokenCase {
	return map[string]tokenCase{
		"no type":           {card, "", only16},
		"card":              {card, `,"type":"ISO14443"`, both2},
		"empty type":        {card, `,"type":""`, noVersion},
		"type of 2.1":       {card, `,"type":"VIN"`, only21},
		"own type":          {card, `,"type":"Fleet"`, only21},
		"type in lowercase": {card, `,"type":"central"`, only21},
		"type of 21 letters": {
			card, `,"type":"a type of 21 letters."`, noVersion,
		},
		// Its idToken is empty, and a path is not.
		"no authorization": {card, `,"type":"NoAuthorization"`, noVersion},
	}
}

// lengthCases are about the text of an id token and of its group.
func lengthCases() map[string]tokenCase {
	text := func(length int) string { return strings.Repeat(letter, length) }
	group := func(length int) string {
		return central + groupToken(text(length), typeCentral)
	}

	return map[string]tokenCase{
		"longest of 2.0.1":       {text(max201), central, both2},
		"too long for 2.0.1":     {text(max201 + tooMany), central, only21},
		"longest of 2.1":         {text(max21), central, only21},
		"too long for 2.1":       {text(max21 + tooMany), central, noVersion},
		"no identifierString":    {"A%2FB", central, noVersion},
		"longest group of 2.0.1": {card, group(max201), both2},
		"group too long for 2.0.1": {
			card, group(max201 + tooMany), only21,
		},
		"longest group of 2.1":   {card, group(max21), only21},
		"group too long for 2.1": {card, group(max21 + tooMany), noVersion},
	}
}

// memberCases are about the members that only some versions have.
func memberCases() map[string]tokenCase {
	const (
		parent  = `,"parentIdTag":"P"`
		account = `,"account":{"balance":5}`
	)

	return map[string]tokenCase{
		"parent":          {card, parent, only16},
		"type and parent": {card, central + parent, noVersion},
		"group without type": {
			card, central + `,"groupIdToken":{"idToken":"G"}`, noVersion,
		},
		"group of a token without type": {
			card, groupToken("G", typeCentral), noVersion,
		},
		"group with a type of 2.1": {
			card, central + groupToken("G", "VIN"), only21,
		},
		"group without id": {
			card,
			central + groupToken("", typeCentral),
			noVersion,
		},
		"group with another member": {
			card, central + `,"groupIdToken":{"idToken":"G","type":"Central",` +
				`"color":"red"}`, noVersion,
		},
		"group that is null": {
			card, central + `,"groupIdToken":null`, noVersion,
		},
		"account that is null": {card, central + `,"account":null`, noVersion},
		"parent that is null":  {card, `,"parentIdTag":null`, noVersion},
		"group as a text":      {card, central + `,"groupId":"G"`, noVersion},
		"account":              {card, central + account, only21},
		"account without type": {card, account, noVersion},
		"account that is text": {card, central + `,"account":"EUR"`, noVersion},
		"date":                 {card, central + dated + `.123Z"`, both2},
		"date without type":    {card, dated + `.1234Z"`, only16},
		"date with 4 decimals": {card, central + dated + `.1234Z"`, noVersion},
		"date that is not one": {card, central + dated + `"`, noVersion},
	}
}

// Each version of OCPP has its own rules for an id token. The handler applies
// the ones of the version in the request, and never those of another.
func TestIDTokenFollowsItsVersion(t *testing.T) {
	t.Parallel()

	cases := typeCases()
	maps.Copy(cases, lengthCases())
	maps.Copy(cases, memberCases())

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkIDToken(t, control.Version16, test)
			checkIDToken(t, control.Version201, test)
			checkIDToken(t, control.Version21, test)
		})
	}
}

// tokenBody returns a request for an id token of version, with members after
// the status.
func tokenBody(version, status, members string) string {
	return `{"ocppVersion":"` + version + `","status":"` + status + quote +
		members + `}`
}

// groupToken returns the member with the group of an id token of OCPP 2.x.
func groupToken(idToken, kind string) string {
	return `,"groupIdToken":{"idToken":"` + idToken + `","type":"` + kind + `"}`
}

// checkIDToken provisions an id token of version. The Target gets it only when
// it is valid in that version.
func checkIDToken(t *testing.T, version string, test tokenCase) {
	t.Helper()

	status, calls := http.StatusBadRequest, noCalls
	if strings.Contains(test.validIn, version) {
		status, calls = http.StatusNoContent, wantOneCall
	}

	target := newFakeTarget(nil)

	got := serve(t, control.NewHandler(target, ""), http.MethodPut,
		pathIDs+test.idToken, tokenBody(version, accepted, test.members))
	if got.code != status || len(target.calls) != calls {
		t.Errorf("OCPP %s: status %d %s with %d calls, want %d with %d",
			version, got.code, got.Message, len(target.calls), status, calls)
	}
}

// The Target gets the version, the type and the group of an id token.
func TestProvisionTypedIDToken(t *testing.T) {
	t.Parallel()

	const uuid = "0f8fad5b-d9cb-469f-a165-70867728950e"

	for _, version := range []string{control.Version201, control.Version21} {
		target := newFakeTarget(nil)

		got := serve(t, control.NewHandler(target, ""), http.MethodPut,
			pathIDs+uuid, tokenBody(version, noCredit,
				`,"type":"ISO14443"`+groupToken(uuid, "Local")))
		if got.code != http.StatusNoContent {
			t.Fatalf(want204, got.code)
		}

		want := control.IDToken{
			OCPPVersion: version, Status: noCredit, ExpiryDate: nil,
			Type: "ISO14443", GroupID: uuid, GroupType: "Local", Account: nil,
		}

		sent := target.calls[firstCall]
		if sent.idTag != uuid || !reflect.DeepEqual(*sent.token, want) {
			t.Fatalf("call = %s %+v, want %s %+v",
				sent.idTag, *sent.token, uuid, want)
		}
	}
}

// OCPP 1.6 has four statuses of a stored token, and OCPP 2.x nine. ConcurrentTx
// comes from a transaction.
func TestIDTokenStatus(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		version, status, members string
		want                     int
	}{
		{control.Version16, noCredit, "", http.StatusBadRequest},
		{control.Version16, concurrentTx, "", http.StatusBadRequest},
		{control.Version201, noCredit, central, http.StatusNoContent},
		{control.Version201, "Maybe", central, http.StatusBadRequest},
		{control.Version201, concurrentTx, central, http.StatusBadRequest},
		{control.Version21, "NotAtThisTime", central, http.StatusNoContent},
		{control.Version21, "Maybe", central, http.StatusBadRequest},
		{control.Version21, concurrentTx, central, http.StatusBadRequest},
		{noVersion, accepted, "", http.StatusBadRequest},
		{"2.0", accepted, central, http.StatusNotImplemented},
	} {
		got := serve(t, control.NewHandler(newFakeTarget(nil), ""),
			http.MethodPut, pathToken,
			tokenBody(test.version, test.status, test.members))
		if got.code != test.want {
			t.Errorf("OCPP %s, %s: status = %d, want %d",
				test.version, test.status, got.code, test.want)
		}
	}
}

// A request of an older Octane has no version. The answer says what is missing.
func TestIDTokenWithoutVersion(t *testing.T) {
	t.Parallel()

	got := serve(t, control.NewHandler(newFakeTarget(nil), ""),
		http.MethodPut, pathToken, bodyAccepted)
	if got.code != http.StatusBadRequest ||
		!strings.Contains(got.Message, "ocppVersion") {
		t.Errorf("%d %q, want 400 about ocppVersion", got.code, got.Message)
	}
}
