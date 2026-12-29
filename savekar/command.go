package savekar

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/evcorehq/octaneadapters/control"
)

// The names of fields that more than one call takes.
const (
	connectorID = "connectorId"
	keyField    = "key"
	valueField  = "value"
)

// call is a request to /api/ocpp.
type call struct {
	body map[string]any
	path string
}

// fields are the fields of a command that a call takes.
type fields struct {
	path     string
	needed   []string
	optional []string
}

// callFor returns the call for an action, and what it takes.
func callFor(action string) (fields, bool) {
	calls := map[string]fields{
		"ChangeConfiguration": {
			path:   "/api/ocpp/set-configuration",
			needed: []string{keyField, valueField}, optional: nil,
		},
		"GetConfiguration": {
			path:   "/api/ocpp/get-configuration",
			needed: nil, optional: []string{keyField},
		},
		"RemoteStartTransaction": {
			path:   "/api/ocpp/remote-start",
			needed: []string{connectorID, "idTag"}, optional: nil,
		},
		"RemoteStopTransaction": {
			path:   "/api/ocpp/remote-stop",
			needed: []string{"transactionId"}, optional: nil,
		},
		"Reset": {
			path:   "/api/ocpp/reset",
			needed: []string{"type"}, optional: nil,
		},
		"TriggerMessage": {
			path: "/api/ocpp/trigger-message",
			needed: []string{
				"requestedMessage",
			},
			optional: []string{connectorID},
		},
		"UnlockConnector": {
			path:   "/api/ocpp/unlock",
			needed: []string{connectorID}, optional: nil,
		},
	}
	found, ok := calls[action]

	return found, ok
}

// commandCall returns the call that sends the command.
func commandCall(action string, payload json.RawMessage) (*call, error) {
	takes, found := callFor(action)
	if !found {
		return nil, fmt.Errorf("%w: the CSMS has no call for %s",
			control.ErrNotSupported, action)
	}

	var body map[string]any

	err := json.Unmarshal(payload, &body)
	if err != nil || body == nil {
		return nil, fmt.Errorf("%w: %s without a JSON object",
			control.ErrNotSupported, action)
	}

	err = takes.check(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}

	if value, has := body[valueField]; has {
		body = map[string]any{"configurationKey": []map[string]any{
			{keyField: body[keyField], valueField: value},
		}}
	}

	return &call{path: takes.path, body: body}, nil
}

// check refuses a command that the call would not send as it is.
func (f fields) check(body map[string]any) error {
	for _, name := range f.needed {
		if _, has := body[name]; !has {
			return fmt.Errorf("%w: the CSMS needs %s",
				control.ErrNotSupported, name)
		}
	}

	for name := range body {
		if !slices.Contains(f.needed, name) &&
			!slices.Contains(f.optional, name) {
			return fmt.Errorf("%w: the CSMS sends no %s",
				control.ErrNotSupported, name)
		}
	}

	return nil
}
