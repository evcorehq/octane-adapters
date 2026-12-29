//go:build !functional && !integration

package csms_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// FuzzDecodeKnown decodes any text. What it takes gives the same value when it
// is written and read again.
func FuzzDecodeKnown(f *testing.F) {
	for _, seed := range []string{
		`{"known":1}`, `{"known":1,"other":2}`, `{"known":"1"}`, `{}`,
		`[]`, `null`, `{"known":`, ``,
	} {
		f.Add(seed)
	}

	f.Fuzz(checkDecodeKnown)
}

type object struct {
	Text  *string `json:"text"`
	Known int     `json:"known"`
}

func checkDecodeKnown(t *testing.T, text string) {
	var got, again object

	err := csms.DecodeKnown(json.RawMessage(text), &got)
	if errors.Is(err, control.ErrNotSupported) {
		return
	}

	written, writeErr := json.Marshal(got)

	err = errors.Join(err, writeErr, csms.DecodeKnown(written, &again))
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Errorf("%s: %+v, then %+v, %v", text, got, again, err)
	}
}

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

func TestReadAccount(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]error{
		"":                                   nil,
		`{"balance":5}`:                      nil,
		`{"energyTransfer":["AC","DC_BPT"]}`: nil,
		`{"energyTransfer":["AC"]}`:          control.ErrNotSupported,
		`{"tariff":{}}`:                      control.ErrNotSupported,
	} {
		var data json.RawMessage
		if text != "" {
			data = json.RawMessage(text)
		}

		_, err := csms.ReadAccount("CSMS", data)
		if !errors.Is(err, want) {
			t.Errorf("ReadAccount(%s) = %v, want %v", text, err, want)
		}
	}
}
