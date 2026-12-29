package iobroker

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// ownTag is the id token that ioBroker.ocpp puts in each
	// RemoteStartTransaction.
	ownTag = "ioBroker"

	turnOn  = "true"
	turnOff = "false"
	// noLimit is the value of chargeLimit that clears the charging profiles.
	noLimit = "0"

	connectorField = "connectorId"
	typeField      = "type"
	keyField       = "key"
	valueField     = "value"
	tagField       = "idTag"
)

// change is a new value for a state of a station.
type change struct {
	state string
	value string
	// text is true when ioBroker must keep the value as a text.
	text bool
}

// command has the fields of a command, as text.
type command map[string]string

// changeFor returns the change that makes ioBroker.ocpp send the command.
func changeFor(action string, payload json.RawMessage) (change, error) {
	wanted, found := change{state: "", value: "", text: false}, false

	sent, err := parse(payload)
	if err == nil {
		wanted, found = sent.change(action)
	}

	if !found {
		return wanted, fmt.Errorf("%w: ioBroker.ocpp has no state that sends "+
			"%s %s", control.ErrNotSupported, action, payload)
	}

	return wanted, nil
}

// parse reads the payload of a command.
func parse(payload json.RawMessage) (command, error) {
	var fields map[string]any

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()

	err := decoder.Decode(&fields)
	if err != nil {
		return nil, fmt.Errorf("read the payload: %w", err)
	}

	sent := command{}
	for name, value := range fields {
		sent[name] = fmt.Sprint(value)
	}

	return sent, nil
}

// change returns the change for the action. It is false for a command that
// ioBroker.ocpp cannot send as it is.
func (c command) change(action string) (change, bool) {
	connector := c[connectorField]

	switch action {
	case "ChangeAvailability":
		return c.availability()
	case "ChangeConfiguration":
		return change{"configuration." + c[keyField], c[valueField], true},
			safeName.MatchString(c[keyField]) && c.has(keyField, valueField)
	case "ClearChargingProfile":
		return change{connector + ".chargeLimit", noLimit, false},
			c.has(connectorField)
	case "RemoteStartTransaction":
		return change{connector + ".transactionActive", turnOn, false},
			c[tagField] == ownTag && c.has(connectorField, tagField)
	case "Reset":
		button, known := map[string]string{
			"Soft": "0.softReset", "Hard": "0.hardReset",
		}[c[typeField]]

		return change{button, turnOn, false}, known && c.has(typeField)
	default:
		return change{"", "", false}, false
	}
}

// availability returns the change for ChangeAvailability.
func (c command) availability() (change, bool) {
	value, known := map[string]string{
		"Operative": turnOn, "Inoperative": turnOff,
	}[c[typeField]]

	return change{c[connectorField] + ".availability", value, false},
		known && c.has(connectorField, typeField)
}

// has is true when the command has these fields and no other.
func (c command) has(names ...string) bool {
	for _, name := range names {
		if _, found := c[name]; !found {
			return false
		}
	}

	return len(c) == len(names)
}
