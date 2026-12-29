package ocppmanager

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	unlock      = "UnlockConnector"
	resetAction = "Reset"
)

// command has the fields of the commands that OCPP Manager can send.
type command struct {
	Connector *int   `json:"connectorId"`
	Type      string `json:"type"`
}

// parse reads a command. It returns an error for one that OCPP Manager cannot
// send as it is.
func parse(action string, payload json.RawMessage) (command, error) {
	var sent command

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&sent)

	switch {
	case err != nil:
	case action == unlock && sent.Connector != nil && sent.Type == "":
		return sent, nil
	case action == resetAction && sent.Connector == nil && sent.Type != "":
		return sent, nil
	default:
	}

	return sent, fmt.Errorf("%w: OCPP Manager cannot send %s %s",
		control.ErrNotSupported, action, payload)
}
