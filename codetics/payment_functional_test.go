//go:build !unit && !integration

package codetics_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"testing"

	"github.com/evcorehq/octaneadapters/codetics"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	remoteStart  = "POST " + stationURL + "/commands/remote-start "
	validateCode = "POST /api/v1/payments/qr/validate"
	cardPayment  = `{"evseId":1,"cardLast4Digits":"1234",` +
		`"limit":{"maxCost":10}}`
	evse = 1

	// Each station of OCPP 2.x gets the tariff that its cost has.
	putTariff = `PUT /api/v1/tariffs/octane-default ` +
		`{"tariffId":"octane-default","currency":"EUR",` +
		`"energy":{"prices":[{"priceKwh":0.25}]}}`
	addTariff = "POST " + stationURL +
		`/tariffs {"tariff_id":"octane-default"}`
)

// scan returns the scan of a QR code.
func scan(fault string) control.QRCode {
	var code control.QRCode

	code.EVSEID = evse
	code.Fault = fault
	code.MaxTime = oneMinute

	return code
}

func TestPaymentRequests(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		do   func(*codetics.Target) error
		want string
	}{
		"terminal": {
			func(target *codetics.Target) error {
				return target.Pay(t.Context(), stationID,
					json.RawMessage(cardPayment))
			},
			`{"id_token":"TOKEN","id_token_type":"DirectPayment",` +
				`"additional_info":[{"additionalIdToken":"1234",` +
				`"type":"CardLast4Digits"}],` +
				`"limits":{"max_cost":10},"evse_id":1}`,
		},
		"QR code": {
			func(target *codetics.Target) error {
				return target.ScanQRCode(t.Context(), stationID, scan(""))
			},
			`{"id_token":"TOKEN","id_token_type":"DirectPayment",` +
				`"limits":{"max_time":60},"evse_id":1}`,
		},
	} {
		csms := new(fakeCSMS)

		err := test.do(newTarget(t, csms, nil))
		if err != nil || len(csms.requests) != oneResult {
			t.Errorf("%s: error %v, requests %q", name, err, csms.requests)

			continue
		}

		// Each payment has a new token.
		got := regexp.MustCompile(`"id_token":"\w+"`).ReplaceAllString(
			csms.requests[first], `"id_token":"TOKEN"`)
		if got != remoteStart+test.want {
			t.Errorf("%s: request %q, want %q",
				name, got, remoteStart+test.want)
		}
	}
}

// The CSMS must refuse a QR code with a fault.
func TestFaultyQRCode(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusBadRequest:          nil,
		http.StatusOK:                  control.ErrCSMSRefused,
		http.StatusUnauthorized:        control.ErrCSMSRefused,
		http.StatusInternalServerError: control.ErrCSMSRefused,
		http.StatusBadGateway:          control.ErrCSMSRefused,
	} {
		csms := new(fakeCSMS)
		csms.answers = map[string]int{validateCode: status}

		err := newTarget(t, csms, nil).ScanQRCode(
			t.Context(), stationID, scan(control.QRCodeFaultNoStation))
		if !errors.Is(err, want) {
			t.Errorf("status %d: error = %v, want %v", status, err, want)
		}
	}
}

// The CSMS must be able to read the address, so that it checks the password.
func TestFaultyQRCodeAddress(t *testing.T) {
	t.Parallel()

	csms := new(fakeCSMS)
	csms.answers = map[string]int{validateCode: http.StatusBadRequest}

	err := newTarget(t, csms, nil).ScanQRCode(
		t.Context(), stationID, scan(control.QRCodeFaultWrongTOTP))
	if err != nil {
		t.Fatal(err)
	}

	const want = validateCode +
		` {"url":"https://csms/qr/CP%2001/1?totp=wrong-00"}`
	if csms.requests[first] != want {
		t.Errorf("request = %s, want %s", csms.requests[first], want)
	}
}
