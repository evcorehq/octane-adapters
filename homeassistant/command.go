package homeassistant

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	connectorField   = "connectorId"
	transactionField = "transactionId"
	typeField        = "type"
	keyField         = "key"
	tagField         = "idTag"
	durationField    = "duration"
	unitField        = "chargingRateUnit"
	profileField     = "csChargingProfiles"
	messageField     = "requestedMessage"
	vendorField      = "vendorId"
	messageIDField   = "messageId"
	dataField        = "data"

	// deviceData, connectorData, keyData and entityData are fields of the
	// services.
	deviceData    = "devid"
	connectorData = "conn_id"
	keyData       = "ocpp_key"
	entityData    = "entity_id"

	// wholeStation is the connector id of the station itself.
	wholeStation = "0"
	// firstConnector is the connector id of the first connector.
	firstConnector = "1"
	oneKey         = 1

	// connectorPart is before the connector id in the name of an entity.
	connectorPart     = "_connector_"
	transactionSuffix = "_transaction_id"
	sensorPrefix      = "sensor."
	switchPrefix      = "switch."
	buttonPrefix      = "button."
	resetSuffix       = "_reset"
)

// service is a service of Home Assistant, which its pages call an action.
type service struct {
	data map[string]any
	name string
	// transaction is the transaction that the service stops, when it stops one.
	transaction string
	// entities has the names that the entity of the service can have, when it
	// is for one entity.
	entities []string
	// answers is true for a service that Home Assistant runs only for a caller
	// that wants the answer.
	answers bool
}

// command has the fields of a command.
type command map[string]json.RawMessage

// parse reads the payload of a command.
func parse(payload json.RawMessage) (command, error) {
	var sent command

	err := json.Unmarshal(payload, &sent)
	if err != nil {
		return nil, fmt.Errorf("%w: the payload is no JSON object",
			control.ErrNotSupported)
	}

	return sent, nil
}

// service returns the service that sends the action with exactly the fields of
// the command. It is false when there is none.
func (c command) service(stationID, action string) (service, bool) {
	switch action {
	case "ChangeAvailability":
		return c.availability(stationID)
	case "GetConfiguration":
		return c.getConfiguration(stationID)
	case "RemoteStopTransaction":
		return c.stop()
	case "Reset":
		return entityService("button/press", resetButton(stationID)),
			c.has(typeField) && c.text(typeField) == "Hard"
	case "UnlockConnector":
		return c.unlock(stationID)
	default:
		return c.direct(stationID, action)
	}
}

// direct returns the service for an action of which each field has a field in
// the service.
func (c command) direct(stationID, action string) (service, bool) {
	form, found := forms()[action]
	if !found || !c.fits(form) {
		return noService(), false
	}

	data := map[string]any{deviceData: stationID}
	for name, value := range c {
		data[form.fields[name]] = value
	}

	return service{data, "ocpp/" + form.name, "", nil, form.answers}, true
}

// fits is true when the command has each field that the form needs, and no
// field that the form does not have.
func (c command) fits(form form) bool {
	for name := range c {
		if _, known := form.fields[name]; !known {
			return false
		}
	}

	for name := range form.fields {
		if _, found := c[name]; !found &&
			!slices.Contains(form.optional, name) {
			return false
		}
	}

	return true
}

// getConfiguration returns the service for GetConfiguration, which asks for one
// key or for all.
func (c command) getConfiguration(stationID string) (service, bool) {
	data := map[string]any{deviceData: stationID}
	all := service{data, "ocpp/get_configuration", "", nil, true}

	if c.has() {
		return all, true
	}

	var keys []string

	err := json.Unmarshal(c[keyField], &keys)
	if err != nil || len(keys) > oneKey || !c.has(keyField) {
		return noService(), false
	}

	// An empty list asks for all keys too (OCPP 1.6 section 5.8).
	for _, key := range keys {
		data[keyData] = key
	}

	return all, true
}

// availability returns the service for ChangeAvailability.
func (c command) availability(stationID string) (service, bool) {
	name, known := map[string]string{
		"Operative": "switch/turn_on", "Inoperative": "switch/turn_off",
	}[c.text(typeField)]
	connector := c.text(connectorField)

	entity := switchPrefix + slug(stationID) + "_availability"
	if connector != wholeStation {
		// The three letters "n" are in the integration.
		entity = switchPrefix + slug(stationID) + connectorPart + connector +
			"_connnector_availability"
	}

	return entityService(name, entity),
		known && c.has(connectorField, typeField)
}

// unlock returns the service for UnlockConnector.
func (c command) unlock(stationID string) (service, bool) {
	const unlockButton = "_unlock"

	start := buttonPrefix + slug(stationID)
	connector := c.text(connectorField)
	names := []string{start + connectorPart + connector + unlockButton}

	if connector == firstConnector {
		// A charger with one connector has no connector in the name.
		names = append(names, start+unlockButton)
	}

	return entityService("button/press", names...), c.has(connectorField)
}

// stop returns the service for RemoteStopTransaction.
func (c command) stop() (service, bool) {
	found := entityService("switch/turn_off")
	found.transaction = c.text(transactionField)

	return found, c.has(transactionField)
}

// text returns the text of a field, or the digits of a number.
func (c command) text(name string) string {
	var text string

	err := json.Unmarshal(c[name], &text)
	if err != nil {
		return string(c[name])
	}

	return text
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

// form says which field of a service has the value of a field of a command.
type form struct {
	fields   map[string]string
	name     string
	optional []string
	answers  bool
}

// forms has the services that take the fields of a command. A field is optional
// only when the integration leaves it out of the message too.
func forms() map[string]form {
	return map[string]form{
		"ClearChargingProfile": {
			map[string]string{connectorField: connectorData},
			"clear_profile",
			[]string{connectorField},
			false,
		},
		"DataTransfer": {
			map[string]string{
				vendorField: "vendor_id", messageIDField: "message_id",
				dataField: "data",
			},
			"data_transfer", nil, false,
		},
		"GetCompositeSchedule": {
			map[string]string{
				connectorField: connectorData, durationField: "duration",
				unitField: "charging_rate_unit",
			},
			"get_composite_schedule",
			[]string{unitField},
			true,
		},
		"RemoteStartTransaction": {
			map[string]string{
				connectorField: connectorData,
				tagField:       "id_tag",
			},
			"start_transaction",
			nil,
			false,
		},
		"SetChargingProfile": {
			map[string]string{
				connectorField: connectorData, profileField: "custom_profile",
			},
			"set_charge_rate", nil, false,
		},
		"TriggerMessage": {
			map[string]string{messageField: "requested_message"},
			"trigger_custom_message", nil, false,
		},
	}
}

// noService returns the value for a command without a service.
func noService() service {
	return service{nil, "", "", nil, false}
}

// entityService returns a service for the first of these entities that Home
// Assistant has.
func entityService(name string, entities ...string) service {
	return service{map[string]any{}, name, "", entities, false}
}

// slug returns the station id as it is in the names of entities.
func slug(stationID string) string {
	return strings.ToLower(strings.ReplaceAll(stationID, "-", "_"))
}

// resetButton returns the entity of the reset button of a station.
func resetButton(stationID string) string {
	return buttonPrefix + slug(stationID) + resetSuffix
}

// isTransaction is true for the entity that has the transaction id of a
// connector of the station. The name of a connector can also be the name of
// another station, such as "CP1-connector-2", and only a station has a reset
// button.
func isTransaction(stationID, entity string, states []entityState) bool {
	name, isID := strings.CutSuffix(entity, transactionSuffix)
	name, isSensor := strings.CutPrefix(name, sensorPrefix)
	rest, isStation := strings.CutPrefix(name, slug(stationID))

	if !isID || !isSensor || !isStation || rest == "" {
		return isID && isSensor && isStation
	}

	return strings.HasPrefix(rest, connectorPart) &&
		!slices.ContainsFunc(states, func(one entityState) bool {
			return one.ID == buttonPrefix+name+resetSuffix
		})
}

// chargeSwitch returns the switch that stops the transaction of the entity.
func chargeSwitch(transaction string) string {
	name := strings.TrimPrefix(transaction, sensorPrefix)

	return switchPrefix + strings.TrimSuffix(name, transactionSuffix) +
		"_charge_control"
}
