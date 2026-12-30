//go:build !unit && !integration

package steve_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/testutil"
)

// FuzzPayloads sends any payload with each command whose payload the adapter
// reads. A payload that it refuses sends nothing to the station.
func FuzzPayloads(f *testing.F) {
	for _, seed := range []string{
		`{"listVersion":2,"updateType":"Full"}`,
		`{"listVersion":3,"updateType":"Differential",
			"localAuthorizationList":[{"idTag":"TAG1","idTagInfo":{` +
			groupInfo + `}},{"idTag":"A"}]}`,
		`{"connectorId":1,"csChargingProfiles":{"stackLevel":1,
			"chargingProfilePurpose":"TxProfile","chargingSchedule":{
			"chargingSchedulePeriod":[{"startPeriod":0,"limit":16}]}}}`,
		`{"idTag":"A","connectorId":1}`,
		`{"idTag":"A","chargingProfile":{"transactionId":9}}`,
		`{"certificateHashData":{"hashAlgorithm":"SHA256"}}`,
		`{"listVersion":"x"}`, `{"other":1}`, `{}`, `[]`, `null`,
	} {
		f.Add(seed)
	}

	f.Fuzz(checkPayload)
}

func checkPayload(t *testing.T, payload string) {
	if !json.Valid([]byte(payload)) {
		t.Skip("the control contract takes only JSON")
	}

	fake := newFake()
	fake.tags[firstKey] = groupTag()
	target := registeredWith(t,
		config(t, testutil.Client(fake), testutil.CSMSURL))

	for _, action := range []string{
		localList, setProfile, remoteStart, deleteCertificate,
	} {
		err := target.SendCommand(
			t.Context(), stationID, action, json.RawMessage(payload))
		_, sent := fake.commands[action]

		if sent != (err == nil) {
			t.Errorf("%s: sent = %t with the error %v", action, sent, err)
		}

		// SteVe refuses a certificate that the station did not report.
		if err != nil && !errors.Is(err, control.ErrNotSupported) &&
			!errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf(wrongError, action, err, control.ErrNotSupported)
		}
	}
}
