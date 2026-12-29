package csms

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

// Account is what a CSMS with prepaid cards can keep about the driver of a
// token.
type Account struct {
	// Balance is the credit of a prepaid card, in the currency, or "".
	Balance json.Number `json:"balance"`
	// EnergyTransfer are the energy transfer modes that the driver may use.
	EnergyTransfer []string `json:"energyTransfer"`
}

// ReadAccount returns the account of a token for the CSMS with the name. Such a
// CSMS lets no operator choose the tariff of a driver, and has no list of
// allowed energy transfer modes: it allows each one. So only a list that has a
// mode of bidirectional charging is true for it.
func ReadAccount(name string, data json.RawMessage) (Account, error) {
	var read Account

	if data == nil {
		return read, nil
	}

	err := DecodeKnown(data, &read)
	if err != nil {
		return Account{}, fmt.Errorf(
			"%s cannot store the account %s: %w", name, data, err)
	}

	bidirectional := func(mode string) bool {
		return strings.HasSuffix(mode, "_BPT")
	}

	if read.EnergyTransfer != nil &&
		!slices.ContainsFunc(read.EnergyTransfer, bidirectional) {
		return Account{}, fmt.Errorf("%w: %s allows a driver each energy "+
			"transfer mode", control.ErrNotSupported, name)
	}

	return read, nil
}
