//go:build !unit && !integration

package codetics_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/evcorehq/octaneadapters/codetics"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	setAction    = "SetChargingProfile"
	clearAction  = "ClearChargingProfile"
	updateAction = "UpdateDynamicSchedule"

	profilesURL = "POST " + stationURL + "/charging-profiles"
	set21       = `{"evseId":1,"chargingProfile":{"id":7}}`
	installed   = profilesURL + ` {"charging_profile":{"id":7},"evse_id":1}`
	update21    = `{"chargingProfileId":7,"scheduleUpdate":{"limit":8}}`
	updateURL   = profilesURL + "/7/dynamic-update"
	updated     = updateURL + ` {"schedule_update":{"limit":8}}`
	clearCustom = `{"chargingProfileId":7,"customData":{"vendorId":"x"}}`
	noUpdateID  = `{"scheduleUpdate":{"limit":8}}`
	setNowhere  = `{"chargingProfile":{"id":7}}`
	clearMixed  = `{"id":7,"chargingProfileCriteria":{}}`
	clearTwice  = `{"evseId":2,"chargingProfileCriteria":{"stackLevel":1}}`
	clearInner  = `{"chargingProfileCriteria":{"id":7}}`
)

// raw returns the request that sends a payload as it is.
func raw(action, payload string) string {
	return "POST " + stationURL + "/ocpp/" + action + " " + payload
}

// The CSMS keeps a charging profile only when its API for profiles sends it.
func TestProfileCommands(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ action, payload, want string }{
		"set": {setAction, set21, installed},
		"set in OCPP 1.6": {
			setAction, `{"connectorId":1,"csChargingProfiles":{"id":7}}`,
			installed,
		},
		"clear an id": {
			clearAction, `{"chargingProfileId":7}`,
			profilesURL + `/clear {"profile_id":7}`,
		},
		"clear by criteria": {
			clearAction, `{"chargingProfileCriteria":{"evseId":1,` +
				`"chargingProfilePurpose":"TxProfile","stackLevel":2}}`,
			profilesURL +
				`/clear {"evse_id":1,"purpose":"TxProfile","stack_level":2}`,
		},
		"clear in OCPP 1.6": {
			clearAction, `{"id":7,"connectorId":1}`,
			profilesURL + `/clear {"profile_id":7,"evse_id":1}`,
		},
		"update": {updateAction, update21, updated},
		"unknown member": {
			clearAction, clearCustom, raw(clearAction, clearCustom),
		},
		"set without an EVSE": {
			setAction, setNowhere, raw(setAction, setNowhere),
		},
		"clear of two versions": {
			clearAction, clearMixed, raw(clearAction, clearMixed),
		},
		"clear of an EVSE next to criteria": {
			clearAction, clearTwice, raw(clearAction, clearTwice),
		},
		"clear of an id in the criteria": {
			clearAction, clearInner, raw(clearAction, clearInner),
		},
		"update without an id": {
			updateAction, noUpdateID, raw(updateAction, noUpdateID),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			request{
				func(target *codetics.Target) error {
					return target.SendCommand(t.Context(), stationID,
						test.action, json.RawMessage(test.payload))
				},
				[]string{test.want},
			}.check(t)
		})
	}
}

// The API for profiles refuses some requests before it sends anything. The
// operator can still send those.
func TestProfileCommandsRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		url, action, payload, first string
		status                      int
	}{
		"conflict": {
			profilesURL, setAction, set21, installed, http.StatusConflict,
		},
		"profile not known": {
			updateURL, updateAction, update21, updated, http.StatusNotFound,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			csms := new(fakeCSMS)
			csms.answers = map[string]int{test.url: test.status}

			err := newTarget(t, csms, nil).SendCommand(t.Context(), stationID,
				test.action, json.RawMessage(test.payload))

			want := []string{test.first, raw(test.action, test.payload)}
			if err != nil || !slices.Equal(csms.requests, want) {
				t.Errorf("error %v, requests %q, want %q",
					err, csms.requests, want)
			}
		})
	}
}

// After these answers the station may have the command already, or the CSMS
// takes no command at all. So the adapter does not send it again.
func TestProfileCommandsFailed(t *testing.T) {
	t.Parallel()

	for _, status := range []int{
		http.StatusUnauthorized, http.StatusInternalServerError,
	} {
		csms := new(fakeCSMS)
		csms.answers = map[string]int{profilesURL: status}

		err := newTarget(t, csms, nil).SendCommand(t.Context(), stationID,
			setAction, json.RawMessage(set21))
		if !errors.Is(err, control.ErrCSMSRefused) ||
			!slices.Equal(csms.requests, []string{installed}) {
			t.Errorf("status %d: error %v, requests %q",
				status, err, csms.requests)
		}
	}
}
