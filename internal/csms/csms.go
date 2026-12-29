// Package csms has what the adapters of the CSMSs share.
package csms

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/evcorehq/octaneadapters/control"
)

// DecodeKnown decodes a JSON object into target. A member that target does not
// have is one that the CSMS has no place for, so the error is
// [control.ErrNotSupported].
func DecodeKnown(content json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(target)
	if err != nil {
		return fmt.Errorf("%w: %w", control.ErrNotSupported, err)
	}

	return nil
}
