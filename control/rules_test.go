//go:build !functional && !integration

package control

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	testCard     = "AABBCCDD"
	testAccepted = "Accepted"
	testCentral  = "Central"

	// The longest id tokens of OCPP 1.6, OCPP 2.0.1 and OCPP 2.1.
	longest16  = 20
	longest201 = 36
	longest21  = 255
	// tooMany is the first length that a limit does not allow.
	tooMany = 1

	wantRule = "OCPP %s: got %v, want valid = %t"
)

// errRefused stands for the refusal of a rule that gives no error.
var errRefused = errors.New("refused")

// in16, in2, in21 and inAll are the versions in which a value is valid.
func in16() []string  { return []string{Version16} }
func in2() []string   { return []string{Version201, Version21} }
func in21() []string  { return []string{Version21} }
func inAll() []string { return append(in16(), in2()...) }

// checkVersions runs a rule in every version. It must accept the value in the
// versions of validIn only.
func checkVersions(
	t *testing.T, validIn []string, rule func(version string) error,
) {
	t.Helper()

	for _, version := range []string{Version16, Version201, Version21} {
		err, valid := rule(version), slices.Contains(validIn, version)
		if (err == nil) != valid {
			t.Errorf(wantRule, version, err, valid)
		}
	}
}

// OCPP 1.6: 16 to 20 bytes in hexadecimal digits (Security Whitepaper,
// A00.FR.205). OCPP 2.x: a passwordString of 16 to 64 characters (Part 2,
// A00.FR.205).
func TestCheckPassword(t *testing.T) {
	t.Parallel()

	const (
		text15 = "123456789abcdef"
		text16 = "0" + text15
		text32 = text16 + text16
		text64 = text32 + text32
	)

	for name, test := range map[string]struct {
		password string
		validIn  []string
	}{
		"empty":         {"", nil},
		"15 characters": {text15, nil},
		"16 characters": {text16, in2()},
		"16 bytes":      {text32, inAll()},
		"20 bytes":      {text32 + "01234567", inAll()},
		"21 bytes":      {text32 + "0123456789", in2()},
		"64 characters": {text64, in2()},
		"65 characters": {text64 + "0", nil},
		"a slash":       {text16 + "/", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkVersions(t, test.validIn, func(version string) error {
				return checkPassword(version, test.password)
			})
		})
	}
}

// tokenBodyOf returns an id token without a version. The type "" stands for a
// token without a type.
func tokenBodyOf(kind string) idTokenBody {
	body := idTokenBody{
		OCPPVersion: "", Status: testAccepted, ExpiryDate: nil,
		ParentIDTag: nil, Type: nil, GroupIDToken: nil, Account: nil,
	}
	if kind != "" {
		body.Type = &kind
	}

	return body
}

// OCPP 1.6, sections 7.27 and 7.28; OCPP 2.0.1 Part 2, sections 2.28 and 3.43;
// OCPP 2.1 Part 2, section 2.61.
func TestParseIDTokenBody(t *testing.T) {
	t.Parallel()

	text := func(length int) string { return strings.Repeat("A", length) }

	typed := tokenBodyOf(testCentral)

	parent := tokenBodyOf("")
	parent.ParentIDTag = new(string)
	*parent.ParentIDTag = testCard

	group := tokenBodyOf(testCentral)
	group.GroupIDToken = &groupIDToken{IDToken: testCard, Type: testCentral}

	noGroupType := tokenBodyOf(testCentral)
	noGroupType.GroupIDToken = &groupIDToken{IDToken: testCard, Type: ""}

	for name, test := range map[string]struct {
		idToken string
		body    idTokenBody
		validIn []string
	}{
		"no type":            {testCard, tokenBodyOf(""), in16()},
		"type":               {testCard, typed, in2()},
		"type of 2.1":        {testCard, tokenBodyOf("VIN"), in21()},
		"parent":             {testCard, parent, in16()},
		"group":              {testCard, group, in2()},
		"group without type": {testCard, noGroupType, nil},
		"longest of 1.6":     {text(longest16), tokenBodyOf(""), in16()},
		"too long for 1.6":   {text(longest16 + tooMany), tokenBodyOf(""), nil},
		"longest of 2.0.1":   {text(longest201), typed, in2()},
		"too long for 2.0.1": {
			text(longest201 + tooMany), typed, in21(),
		},
		"longest of 2.1":   {text(longest21), typed, in21()},
		"too long for 2.1": {text(longest21 + tooMany), typed, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkVersions(t, test.validIn, func(version string) error {
				body := test.body
				body.OCPPVersion = version

				_, err := parseIDTokenBody(test.idToken, body)

				return err
			})
		})
	}
}

// Each version of OCPP has its own messages that the CSMS sends.
func TestIsCSMSAction(t *testing.T) {
	t.Parallel()

	for action, validIn := range map[string][]string{
		"Reset":               inAll(),
		"ChangeConfiguration": in16(),
		"SetVariables":        in2(),
		"SetDefaultTariff":    in21(),
		"BootNotification":    nil,
	} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()

			checkVersions(t, validIn, func(version string) error {
				return checkAction(version, action)
			})
		})
	}
}

func checkAction(version, action string) error {
	if isCSMSAction(version, action) {
		return nil
	}

	return errRefused
}
