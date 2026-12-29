//go:build !functional && !integration

package csms_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

func TestDecodeKnown(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]error{
		`{"known":1}`:           nil,
		`{"known":1,"other":2}`: control.ErrNotSupported,
		`{"known":"1"}`:         control.ErrNotSupported,
	} {
		var got struct {
			Known int `json:"known"`
		}

		err := csms.DecodeKnown(json.RawMessage(text), &got)
		if !errors.Is(err, want) {
			t.Errorf("DecodeKnown(%s) = %v, want %v", text, err, want)
		}
	}
}
