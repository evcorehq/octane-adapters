package chargerocpp

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/octaneadapters/control"
)

// The fields of the API that more than one command has.
const (
	connectorField = "connector_id"
	typeField      = "type"
)

// commandCall returns the name and the body of the API call for an action.
func commandCall(
	action string,
	payload json.RawMessage,
) (string, map[string]json.RawMessage, error) {
	command, ok := calls()[action]
	if !ok {
		return "", nil, fmt.Errorf("%w: the CSMS cannot send %s",
			control.ErrNotSupported, action)
	}

	var sent map[string]json.RawMessage

	err := json.Unmarshal(payload, &sent)
	if err != nil {
		return "", nil, fmt.Errorf("decode the payload of %s: %w", action, err)
	}

	body := make(map[string]json.RawMessage, len(sent))

	for field, value := range sent {
		renamed, ok := command.fields[field]
		if !ok {
			return "", nil, fmt.Errorf("%w: the CSMS cannot send %s with %s",
				control.ErrNotSupported, action, field)
		}

		body[renamed] = value
	}

	return command.name, body, nil
}

// call is a command of the API.
type call struct {
	// fields has the name in the API of each field of the payload.
	fields map[string]string
	name   string
}

// calls returns the call for each action that the CSMS can send.
func calls() map[string]call {
	const (
		connectorID = "connectorId"
		key         = "key"
	)

	return map[string]call{
		"ChangeAvailability": {
			name: "change-availability",
			fields: map[string]string{
				connectorID: connectorField, typeField: typeField,
			},
		},
		"ChangeConfiguration": {
			name:   "change-configuration",
			fields: map[string]string{key: key, "value": "value"},
		},
		"ClearCache": {name: "clear-cache", fields: nil},
		"GetConfiguration": {
			name: "get-configuration", fields: map[string]string{key: "keys"},
		},
		"RemoteStartTransaction": {
			name: "remote-start",
			fields: map[string]string{
				connectorID: connectorField, "idTag": "id_tag",
			},
		},
		"RemoteStopTransaction": {
			name:   "remote-stop",
			fields: map[string]string{"transactionId": "transaction_id"},
		},
		"Reset": {
			name: "reset", fields: map[string]string{typeField: typeField},
		},
		"TriggerMessage": {
			name: "trigger-message",
			fields: map[string]string{
				connectorID:        connectorField,
				"requestedMessage": "requested_message",
			},
		},
		"UnlockConnector": {
			name:   "unlock",
			fields: map[string]string{connectorID: connectorField},
		},
	}
}
