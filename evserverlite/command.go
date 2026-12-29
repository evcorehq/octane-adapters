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

	path, err := commandPath(station.Version, action)
	if err != nil {
		return err
	}

	if !station.Connected {
		return fmt.Errorf("%w: station %q is not connected",
			control.ErrCSMSRefused, stationID)
	}

	err = t.send(ctx, http.MethodPost, stationPath(stationID)+path, command{
		Action: action, Version: station.Version, Payload: payload,
	}, nil)
	if errors.Is(err, control.ErrCSMSRefused) &&
		strings.Contains(err.Error(), protectedSetting) {
		return fmt.Errorf("%w: %w", control.ErrNotSupported, err)
	}

	return err
}

// commandPath returns the path of the command below the one of the station.
func commandPath(version, action string) (string, error) {
	switch action {
	case "CertificateSigned", "SetNetworkProfile":
	case "InstallCertificate", "DeleteCertificate":
		if version == control.Version16 {
			return "/certificate/commands", nil
		}
	default:
		return "/commands", nil
	}

	return "", fmt.Errorf("%w: the server has no API for %s in OCPP %s",
		control.ErrNotSupported, action, version)
}
