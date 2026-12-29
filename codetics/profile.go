package codetics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/evcorehq/octaneadapters/control"
)

// profileCommand is the payload of a command for charging profiles, of any
// OCPP version.
type profileCommand struct {
	EVSEID          *int            `json:"evseId"`
	ConnectorID     *int            `json:"connectorId"`
	ID              *int            `json:"id"`
	ProfileID       *int            `json:"chargingProfileId"`
	StackLevel      *int            `json:"stackLevel"`
	Purpose         *string         `json:"chargingProfilePurpose"`
	Criteria        *profileCommand `json:"chargingProfileCriteria"`
	Profile         json.RawMessage `json:"chargingProfile"`
	Profile16       json.RawMessage `json:"csChargingProfiles"`
	DynamicSchedule json.RawMessage `json:"scheduleUpdate"`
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

// profileRequest returns the path below the station and the body that do the
// command with the charging profiles of the CSMS. It returns no path when the
// command has no such request, or when the request can't say the same.
func profileRequest(action string, payload json.RawMessage) (string, any) {
	const path = "/charging-profiles"

	var cmd profileCommand

	err := decodeKnown(payload, &cmd)
	if err != nil || !cmd.complete(action) {
		return "", nil
	}

	switch action {
	case "SetChargingProfile":
		return path, cmd.set()
	case "ClearChargingProfile":
		return path + "/clear", cmd.clear()
	case "UpdateDynamicSchedule":
		return path + "/" + strconv.Itoa(*cmd.ProfileID) + "/dynamic-update",
			updateProfile{DynamicSchedule: cmd.DynamicSchedule}
	default:
		return "", nil
	}
}

// complete reports whether a request of the API can say the same as the
// command.
func (c profileCommand) complete(action string) bool {
	switch action {
	case "SetChargingProfile":
		return c.EVSEID != nil || c.ConnectorID != nil
	case "ClearChargingProfile":
		return c.Criteria == nil || c.ID == nil
	default:
		return c.ProfileID != nil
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

// clear returns the body for ClearChargingProfile.
func (c profileCommand) clear() clearProfile {
	if c.Criteria != nil {
		body := c.Criteria.clear()
		body.ProfileID = c.ProfileID

		return body
	}

	body := clearProfile{
		ProfileID: c.ProfileID, EVSEID: c.EVSEID,
		Purpose: c.Purpose, StackLevel: c.StackLevel,
	}
	if c.ID != nil {
		body.ProfileID = c.ID
	}

	if c.ConnectorID != nil {
		body.EVSEID = c.ConnectorID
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
		if errors.Is(err, errStationAnswer) ||
			!errors.Is(err, control.ErrCSMSRefused) &&
				!errors.Is(err, control.ErrUnknownStation) {
			return err
		}
	}

	return t.send(ctx, http.MethodPost,
		stationPath(stationID)+"/ocpp/"+action, payload, nil)
}
