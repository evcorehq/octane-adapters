//go:build !unit && !integration

package steve_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	setProfile        = "SetChargingProfile"
	remoteStart       = "RemoteStartTransaction"
	deleteCertificate = "DeleteCertificate"

	// firstProfile is the number that the fake gives the first profile.
	firstProfile = 70
)

// storeProfile takes the form of a charging profile. It refuses one without a
// purpose in the form of SteVe.
func (f *fakeSteve) storeProfile(
	writer http.ResponseWriter,
	req *http.Request,
) {
	_ = req.ParseForm()

	if req.PostForm.Get("chargingProfilePurpose") == "" {
		_, _ = writer.Write([]byte(`<div class="error"><li>no</li></div>`))

		return
	}

	f.profiles = append(f.profiles, maps.Clone(req.PostForm))

	http.Redirect(
		writer, req, "/steve/manager/chargingProfiles", http.StatusFound)
}

func (f *fakeSteve) findProfile(
	writer http.ResponseWriter,
	description string,
) {
	for index, fields := range f.profiles {
		if fields.Get("description") == description {
			_, _ = fmt.Fprintf(writer, `<a href=`+
				`"/steve/manager/chargingProfiles/details/%d">`,
				firstProfile+index)
		}
	}
}

type profileCase struct {
	action, payload, command string
	fields                   map[string]string
}

// profileCases are commands with a profile, and the form for the profile.
func profileCases() map[string]profileCase {
	const (
		schedule = `"chargingSchedule":{"chargingRateUnit":"A","duration":60,
			"startSchedule":"2026-01-02T03:04:05Z","minChargingRate":1.5,
			"chargingSchedulePeriod":[{"startPeriod":0,"limit":16.0,
			"numberPhases":3},{"startPeriod":30,"limit":8.0}]}`
		validity = `"validFrom":"2026-01-02T03:04:05Z",
			"validTo":"2026-01-03T00:00:00Z",`
	)

	return map[string]profileCase{
		"default profile": {
			setProfile, `{"connectorId":1,"csChargingProfiles":{
				"chargingProfileId":5,"stackLevel":2,` + validity + `
				"chargingProfilePurpose":"TxDefaultProfile",
				"chargingProfileKind":"Recurring","recurrencyKind":"Daily",` +
				schedule + `}}`,
			`{"connectorId":1,"chargingProfilePk":70}`,
			map[string]string{
				"stackLevel":          "2",
				purposeField:          "TX_DEFAULT_PROFILE",
				"chargingProfileKind": "RECURRING",
				"recurrencyKind":      "DAILY",
				"validFrom":           "2026-01-02 03:03",
				"validTo":             "2026-01-03 00:00",
				"startSchedule":       "2026-01-02 03:04",
				"durationInSeconds":   "60",
				"chargingRateUnit":    "A",
				"minChargingRate":     "1.5",

				"schedulePeriods[0].powerLimit":           "16.0",
				"schedulePeriods[0].numberPhases":         "3",
				"schedulePeriods[1].startPeriodInSeconds": "30",
			},
		},
		"profile of a transaction": {
			setProfile, `{"connectorId":1,"csChargingProfiles":{
				"transactionId":9,"stackLevel":0,` + validity + `
				"chargingProfilePurpose":"TxProfile",
				"chargingProfileKind":"Absolute",` + schedule + `}}`,
			`{"connectorId":1,"chargingProfilePk":70,"transactionId":9}`,
			map[string]string{
				purposeField: "TX_PROFILE", "validFrom": "",
				"validTo": "", "startSchedule": "", "recurrencyKind": "",
				"chargingProfileKind": "RELATIVE", "durationInSeconds": "60",
			},
		},
		"start with a profile": {
			remoteStart, `{"idTag":"A","connectorId":1,"chargingProfile":{
				"chargingProfilePurpose":"TxProfile"}}`,
			`{"idTag":"A","connectorId":1,"chargingProfilePk":70}`,
			map[string]string{purposeField: "TX_PROFILE"},
		},
		"start without one": {
			remoteStart, `{"idTag":"A"}`, `{"idTag":"A"}`, nil,
		},
	}
}

// SteVe sends stored profiles only, and takes times without seconds.
func TestTarget_SendCommand_Profiles(t *testing.T) {
	t.Parallel()

	for name, test := range profileCases() {
		fake, target := registered(t)

		err := target.SendCommand(
			t.Context(), stationID, test.action, json.RawMessage(test.payload))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		checkCommand(t, name, fake.commands[test.action], test.command)
		checkFields(t, name, fake, test.fields)
	}
}

// checkFields compares fields of the first stored profile.
func checkFields(
	t *testing.T,
	name string,
	fake *fakeSteve,
	fields map[string]string,
) {
	t.Helper()

	for field, want := range fields {
		if got := fake.profiles[none].Get(field); got != want {
			t.Errorf("%s: %s = %q, want %q", name, field, got, want)
		}
	}
}

// checkCommand compares the body of an operation with a JSON text.
func checkCommand(t *testing.T, name string, got map[string]any, text string) {
	t.Helper()

	want := map[string]any{}
	_ = json.Unmarshal([]byte(text), &want)
	want["chargeBoxIdList"] = []any{stationID}

	if !reflect.DeepEqual(got, want) {
		t.Errorf(wrongError, name, got, want)
	}
}

// installedPage is the page of SteVe with one certificate.
const installedPage = `<tr>
	<td>SHA256</td><td>AA</td><td>BB</td><td>1F</td><td>2026-01-01</td>
	<td><form action="/steve/manager/certificates/installed/delete/12"
	method="post"></form></td></tr>`

func TestTarget_SendCommand_DeleteCertificate(t *testing.T) {
	t.Parallel()

	const hashes = `{"certificateHashData":{"hashAlgorithm":"SHA256",
		"issuerNameHash":"AA","issuerKeyHash":"BB","serialNumber":%q}}`

	fake, target := registered(t)
	fake.installed = installedPage

	err := target.SendCommand(t.Context(), stationID, deleteCertificate,
		json.RawMessage(fmt.Sprintf(hashes, "1F")))
	if err != nil {
		t.Fatal(err)
	}

	checkCommand(t, deleteCertificate, fake.commands[deleteCertificate],
		`{"installedCertificateId":12}`)

	err = target.SendCommand(t.Context(), stationID, deleteCertificate,
		json.RawMessage(fmt.Sprintf(hashes, "20")))
	if !errors.Is(err, control.ErrCSMSRefused) {
		t.Errorf(wrongError, "unknown", err, control.ErrCSMSRefused)
	}
}

// A payload of another form and a profile that SteVe refuses are errors.
func TestTarget_SendCommand_ProfileErrors(t *testing.T) {
	t.Parallel()

	fake, target := registered(t)

	for _, test := range []struct{ action, payload string }{
		{setProfile, `{"connectorId":1}`},
		{setProfile, noObject},
		{remoteStart, `{"chargingProfile":{}}`},
		{remoteStart, noObject},
		{deleteCertificate, noObject},
	} {
		err := target.SendCommand(
			t.Context(), stationID, test.action, json.RawMessage(test.payload))
		if err == nil {
			t.Errorf("%s %s: no error", test.action, test.payload)
		}
	}

	if len(fake.commands) != none {
		t.Errorf("commands: %v", fake.commands)
	}
}

// SteVe takes no date in the past, so "now" becomes a moment in the future.
func TestTarget_SendCommand_DateInThePast(t *testing.T) {
	t.Parallel()

	const old = "2020-01-01T00:00:00Z"

	fake, target := registered(t)
	before := time.Now()

	err := target.SendCommand(t.Context(), stationID, "UpdateFirmware",
		json.RawMessage(`{"location":"ftp://a","retrieveDate":"`+old+`"}`))
	if err != nil {
		t.Fatal(err)
	}

	text := fmt.Sprint(fake.commands["UpdateFirmware"]["retrieveDateTime"])

	date, err := time.Parse(time.RFC3339, text)
	if err != nil || !date.After(before) {
		t.Errorf("retrieveDateTime = %s, want a time after %s", text, before)
	}
}
