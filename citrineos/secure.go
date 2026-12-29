package citrineos

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	selectEVSE = `query ($id: Int!) {
  rows: Evses(where: {stationId: {_eq: $id}}) { id }
}`
	insertEVSE = `mutation ($object: Evses_insert_input!) {
  insert_Evses_one(object: $object) { id }
}`
	selectConfiguration = `query (
  $name: String!, $tenant: Int!, $key: String!, $value: String!
) {
  rows: ChangeConfigurations(where: {
    ocppConnectionName: {_eq: $name}, tenantId: {_eq: $tenant},
    key: {_ilike: $key}, value: {_eq: $value}
  }) { id }
}`

	// actionChange is the command of OCPP 1.6 that changes a configuration key.
	actionChange = "ChangeConfiguration"
	// keyPassword is the configuration key for the password of an OCPP 1.6
	// station.
	keyPassword = "AuthorizationKey"
	// answerLimit is the time that a station gets to accept a password, and
	// answerPoll the time between two looks at its answer.
	answerLimit = 30 * time.Second
	answerPoll  = 100 * time.Millisecond

	// firstNumber is the number of the EVSE and of its connector.
	firstNumber = 1
)

// ensureConnector gives the station one EVSE with one connector, unless it has
// an EVSE. The ports of CitrineOS for the security profiles 1 to 3 take known
// stations only, and there CitrineOS refuses the StatusNotification of an OCPP
// 1.6 station for a connector that it does not know.
func (t *Target) ensureConnector(ctx context.Context, name string) error {
	stationRow, err := t.stationRowID(ctx, name)
	if err != nil {
		return err
	}

	evse, err := t.firstRowID(ctx, selectEVSE,
		map[string]any{varID: stationRow})
	if err != nil || evse != noID {
		return err
	}

	object := func(extra map[string]any) map[string]any {
		now := t.timestamp()
		extra["stationId"] = stationRow
		extra[fieldTenantID] = t.cfg.TenantID
		extra[fieldCreatedAt] = now
		extra[fieldUpdatedAt] = now

		return extra
	}

	return t.graphQL(ctx, insertEVSE, map[string]any{
		varObject: object(map[string]any{
			"evseTypeId": firstNumber,
			"Connectors": map[string]any{"data": []any{
				object(map[string]any{
					"connectorId":         firstNumber,
					"evseTypeConnectorId": firstNumber,
				}),
			}},
		}),
	}, nil)
}

// keepPassword follows a command when it is a ChangeConfiguration that gives
// an OCPP 1.6 station a new password. It returns at once: the station answers
// later.
func (t *Target) keepPassword(
	ctx context.Context,
	name, action string,
	payload json.RawMessage,
) {
	if action != actionChange {
		return
	}

	var change struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	err := json.Unmarshal(payload, &change)
	if err == nil && strings.EqualFold(change.Key, keyPassword) {
		go t.storeAccepted(context.WithoutCancel(ctx), name, change.Value)
	}
}

// storeAccepted stores a new password of the station after the station
// accepted it. CitrineOS keeps each accepted key of an OCPP 1.6 station, but
// does not use this one as the password. Its operator has to set the password
// too, with setOnCharger: "the station has it already". When the station does
// not accept the password in time, the old one stays. After an error of
// CitrineOS storeAccepted tries again: the station uses the new password.
func (t *Target) storeAccepted(ctx context.Context, name, value string) {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	password, err := passwordText(control.Version16, value)
	if err != nil {
		return
	}

	poll := time.NewTicker(answerPoll)
	defer poll.Stop()

	for {
		row, err := t.firstRowID(ctx, selectConfiguration, map[string]any{
			varName: name, varTenant: t.cfg.TenantID,
			"key": keyPassword, "value": value,
		})
		if err == nil && row != noID &&
			t.setPassword(ctx, name, password) == nil {
			return
		}

		select {
		case <-poll.C:
		case <-ctx.Done():
			return
		}
	}
}
