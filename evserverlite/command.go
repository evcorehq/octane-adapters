package evserverlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

// protectedSetting starts the text of the server for a setting that it changes
// only by itself.
const protectedSetting = "This security parameter is changed from"

// command is a command to a station.
type command struct {
	Action  string          `json:"action"`
	Version string          `json:"ocppVersion"`
	Payload json.RawMessage `json:"payload"`
}

// connection is what the server knows about the connection of a station.
//
//nolint:tagliatelle // the names of the API
type connection struct {
	Version   string `json:"ocpp_version"`
	Connected bool   `json:"connected"`
}

// SendCommand asks the server to send the action to the station. The server
// answers before it sends the command.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	var station connection

	err := unknownStation(t.send(
		ctx, http.MethodGet, stationPath(stationID), nil, &station))
	if err != nil {
		return err
	}

	if !station.Connected {
		return fmt.Errorf("%w: station %q is not connected",
			control.ErrCSMSRefused, stationID)
	}

	if reservesStation(action, payload) {
		return fmt.Errorf("%w: a reservation without an EVSE stops the "+
			"commands to all stations", control.ErrNotSupported)
	}

	cmd := command{Action: action, Version: station.Version, Payload: payload}

	done, err := t.secured(ctx, stationID, cmd)
	if done || err != nil {
		return err
	}

	err = t.send(ctx, http.MethodPost, stationPath(stationID)+"/commands",
		cmd, nil)
	if errors.Is(err, control.ErrCSMSRefused) &&
		strings.Contains(err.Error(), protectedSetting) {
		return fmt.Errorf("%w: %w", control.ErrNotSupported, err)
	}

	return err
}

// reservesStation tells whether the request is a ReserveNow of OCPP 2.0.1
// without an EVSE. The server sends it, but fails to store the answer. It then
// tries that again each second, and sends no other command to any station.
func reservesStation(action string, payload json.RawMessage) bool {
	var request struct {
		ID     *int `json:"id"`
		EVSEID *int `json:"evseId"`
	}

	return action == "ReserveNow" && decode(payload, &request) == nil &&
		request.ID != nil && request.EVSEID == nil
}
