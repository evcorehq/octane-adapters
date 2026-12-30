package codetics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// profileCommand is the payload of a SetChargingProfile, of any OCPP version,
// or of an UpdateDynamicSchedule.
type profileCommand struct {
	EVSEID          *int            `json:"evseId"`
	ConnectorID     *int            `json:"connectorId"`
	ProfileID       *int            `json:"chargingProfileId"`
	Profile         json.RawMessage `json:"chargingProfile"`
	Profile16       json.RawMessage `json:"csChargingProfiles"`
	DynamicSchedule json.RawMessage `json:"scheduleUpdate"`
}

// clear16 is the payload of a ClearChargingProfile of OCPP 1.6.
type clear16 struct {
	ID          *int    `json:"id"`
	ConnectorID *int    `json:"connectorId"`
	Purpose     *string `json:"chargingProfilePurpose"`
	StackLevel  *int    `json:"stackLevel"`
}

// clear2 is the payload of a ClearChargingProfile of OCPP 2.x.
type clear2 struct {
	Criteria  criteria2 `json:"chargingProfileCriteria"`
	ProfileID *int      `json:"chargingProfileId"`
}

type criteria2 struct {
	EVSEID     *int    `json:"evseId"`
	Purpose    *string `json:"chargingProfilePurpose"`
	StackLevel *int    `json:"stackLevel"`
}

// setProfile is the body that installs a charging profile.
//
//nolint:tagliatelle // the names of the API
type setProfile struct {
	Profile json.RawMessage `json:"charging_profile"`
	EVSEID  int             `json:"evse_id"`
}

// clearProfile is the body that clears charging profiles.
//
//nolint:tagliatelle // the names of the API
type clearProfile struct {
	ProfileID  *int    `json:"profile_id,omitempty"`
	EVSEID     *int    `json:"evse_id,omitempty"`
	Purpose    *string `json:"purpose,omitempty"`
	StackLevel *int    `json:"stack_level,omitempty"`
}

// updateProfile is the body that changes a dynamic charging profile.
//
//nolint:tagliatelle // the names of the API
type updateProfile struct {
	DynamicSchedule json.RawMessage `json:"schedule_update"`
}

// profilesPath is the path below the station for its charging profiles.
const profilesPath = "/charging-profiles"

// profileRequest returns the path below the station and the body that do the
// command with the charging profiles of the CSMS. It returns no path when the
// command has no such request, or when the request can't say the same.
func profileRequest(action string, payload json.RawMessage) (string, any) {
	if action == "ClearChargingProfile" {
		return clearRequest(payload)
	}

	var cmd profileCommand

	err := csms.DecodeKnown(payload, &cmd)

	switch {
	case err != nil:
		return "", nil
	case action == "SetChargingProfile" &&
		(cmd.EVSEID != nil || cmd.ConnectorID != nil):
		return profilesPath, cmd.set()
	case action == "UpdateDynamicSchedule" && cmd.ProfileID != nil:
		path := profilesPath + "/" + strconv.Itoa(*cmd.ProfileID) +
			"/dynamic-update"

		return path, updateProfile{DynamicSchedule: cmd.DynamicSchedule}
	default:
		return "", nil
	}
}

// clearRequest is [profileRequest] for ClearChargingProfile.
func clearRequest(payload json.RawMessage) (string, any) {
	const path = profilesPath + "/clear"

	var first clear16

	err := csms.DecodeKnown(payload, &first)
	if err == nil {
		return path, clearProfile{
			ProfileID: first.ID, EVSEID: first.ConnectorID,
			Purpose: first.Purpose, StackLevel: first.StackLevel,
		}
	}

	var second clear2

	err = csms.DecodeKnown(payload, &second)
	if err != nil {
		return "", nil
	}

	return path, clearProfile{
		ProfileID: second.ProfileID, EVSEID: second.Criteria.EVSEID,
		Purpose:    second.Criteria.Purpose,
		StackLevel: second.Criteria.StackLevel,
	}
}

// set returns the body for SetChargingProfile.
func (c profileCommand) set() setProfile {
	var body setProfile

	body.Profile = c.Profile
	if c.Profile == nil {
		body.Profile = c.Profile16
	}

	for _, id := range []*int{c.EVSEID, c.ConnectorID} {
		if id != nil {
			body.EVSEID = *id
		}
	}

	return body
}

// sendAction makes the CSMS send action to the station. The CSMS keeps a
// charging profile only when its own API for profiles sends it. That API
// refuses some requests before it sends anything, such as a profile for a
// transaction that it does not know. The operator can still send those as they
// are.
func (t *Target) sendAction(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	path, body := profileRequest(action, payload)
	if path != "" {
		err := t.send(
			ctx, http.MethodPost, stationPath(stationID)+path, body, nil)
		if !errors.Is(err, errInvalidRequest) &&
			!errors.Is(err, control.ErrUnknownStation) {
			return err
		}
	}

	return t.send(ctx, http.MethodPost,
		stationPath(stationID)+"/ocpp/"+action, payload, nil)
}
