package control

import (
	"encoding/hex"
	"errors"
	"regexp"
)

// The length of a password of OCPP 1.6 in bytes (Security Whitepaper,
// A00.FR.205).
const (
	minPasswordBytes = 16
	maxPasswordBytes = 20
)

// The answers to a password that its version does not allow. They leave out the
// password.
var (
	errPassword16 = errors.New("basicAuthPassword: OCPP 1.6 wants " +
		"16 to 20 bytes as hexadecimal digits")
	errPassword2 = errors.New("basicAuthPassword: OCPP 2.x wants " +
		"a passwordString of 16 to 64 characters")
)

// passwordString matches a BasicAuthPassword of OCPP 2.0.1 and OCPP 2.1
// (Part 2, section 2.1.4 and A00.FR.205).
var passwordString = regexp.MustCompile(`^[a-zA-Z0-9*\-_=:+|@.]{16,64}$`)

// checkPassword checks the password of a station by the rules of its version.
func checkPassword(version, password string) error {
	if version != Version16 {
		if !passwordString.MatchString(password) {
			return errPassword2
		}

		return nil
	}

	decoded, err := hex.DecodeString(password)
	if err != nil ||
		len(decoded) < minPasswordBytes || len(decoded) > maxPasswordBytes {
		return errPassword16
	}

	return nil
}
