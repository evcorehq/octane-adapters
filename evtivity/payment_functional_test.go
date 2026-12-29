//go:build !unit && !integration

package evtivity_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	refusedCode = `{"valid":false}`
	addEVSE     = "POST /v1/stations/sta_1/evses"
	postPaid    = "POST /v1/ad-hoc-payments"
	checkCode   = "POST /v1/portal/guest/qr/validate"
	block       = "DELETE /v1/stations/sta_1"

	evse      = 1
	oneMinute = 60
	costLimit = `{"maxCost":10}`

	wrongError = "%s: error = %v, want %v"
)

func TestPay(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listStations: stations(onboarded, protocol16),
		addEVSE:      refusal(http.StatusConflict, "DUPLICATE_EVSE_ID"),
		postPaid:     ok(stored),
	})

	err := target.Pay(t.Context(), stationID, json.RawMessage(
		`{"evseId":1,"cardLast4Digits":"1234","limit":{"maxCost":10.5}}`))
	if err != nil {
		t.Fatal(err)
	}

	csms.check(t, listStations, addEVSE, postPaid)

	for _, part := range []string{
		`"cardLast4Digits":"1234"`, `"evseId":1`, `"maxCostCents":1050`,
		`"stationId":"CP01"`,
	} {
		if !strings.Contains(csms.bodies[postPaid], part) {
			t.Errorf("payment = %s, want %s", csms.bodies[postPaid], part)
		}
	}
}

func TestPayRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		want    error
		payment string
	}{
		"payment": {control.ErrCSMSRefused, `{"evseId":1}`},
		"amount": {
			control.ErrNotSupported, `{"limit":{"maxCost":1e999}}`,
		},
		"amount above an integer": {
			control.ErrNotSupported, `{"limit":{"maxCost":1e300}}`,
		},
		"unknown field": {control.ErrNotSupported, `{"evseId":1,"tip":5}`},
		"limit of the battery": {
			control.ErrNotSupported, `{"evseId":1,"limit":{"maxSoC":80}}`,
		},
	} {
		target, _ := newTarget(t, map[string]answer{
			listStations: stations(onboarded, protocol16),
			addEVSE:      ok(stored),
			postPaid:     refusal(http.StatusBadRequest, "INVALID"),
		})

		err := target.Pay(
			t.Context(), stationID, json.RawMessage(test.payment))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, name, err, test.want)
		}
	}
}

func scan(fault string) control.QRCode {
	return control.QRCode{
		EVSEID: evse, Fault: fault, MaxEnergy: "10000", MaxCost: "",
		MaxTime: oneMinute,
	}
}

func TestScanQRCode(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listStations: stations(onboarded, protocol16),
		addEVSE:      ok(stored), postPaid: ok(stored),
	})

	err := target.ScanQRCode(t.Context(), stationID, scan(""))
	if err != nil {
		t.Fatal(err)
	}

	for _, part := range []string{
		`"maxEnergyWh":10000`, `"maxTimeSeconds":60`,
	} {
		if !strings.Contains(csms.bodies[postPaid], part) {
			t.Errorf("payment = %s, want %s", csms.bodies[postPaid], part)
		}
	}
}

// EVtivity checks a QR code with a fault, and no payment follows.
func TestScanFaultyQRCode(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		want               error
		fault, body, route string
	}{
		{
			nil, control.QRCodeFaultWrongTOTP, refusedCode,
			"/qr/CP01/1/wrongcode/1",
		},
		{
			nil, control.QRCodeFaultNoStation, refusedCode,
			"/qr/1/wrongcode/1",
		},
		{
			control.ErrCSMSRefused, control.QRCodeFaultWrongTOTP,
			`{"valid":true}`, "/qr/",
		},
	} {
		target, csms := newTarget(t, map[string]answer{
			checkCode: ok(test.body),
		})

		err := target.ScanQRCode(t.Context(), stationID, scan(test.fault))
		if !errors.Is(err, test.want) {
			t.Errorf(wrongError, test.fault, err, test.want)
		}

		csms.check(t, checkCode)

		if !strings.Contains(csms.bodies[checkCode], test.route) {
			t.Errorf("code = %s, want %s", csms.bodies[checkCode], test.route)
		}
	}
}

// EVtivity has a limit of the cost as the credit of a prepaid token.
func TestLimitTransaction(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listTokens: ok(storedRows), listDrivers: ok(oneDriver),
		patchToken:  ok(stored),
		patchToken2: ok(stored),
	})

	for name, limit := range map[string]string{
		"no token": costLimit, "energy": `{"maxEnergy":1}`,
	} {
		err := target.LimitTransaction(
			t.Context(), stationID, json.RawMessage(limit))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s: error = %v, want ErrNotSupported", name, err)
		}
	}

	err := target.ProvisionIDToken(
		t.Context(), idToken, token(statusAccepted, kindISO14443))
	if err != nil {
		t.Fatal(err)
	}

	err = target.LimitTransaction(
		t.Context(), stationID, json.RawMessage(costLimit))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(
		csms.bodies[patchToken], `"prepaidBalanceCents":1000`) {
		t.Errorf("token = %s, want 1000 cents", csms.bodies[patchToken])
	}

	if csms.bodies[patchToken2] != "" {
		t.Errorf("token of another type = %s", csms.bodies[patchToken2])
	}
}

// A limit needs an amount, and a token that is still there.
func TestLimitTransactionNotSupported(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listTokens: ok(storedRows), listDrivers: ok(oneDriver),
		patchToken: ok(stored),
	})

	err := target.ProvisionIDToken(
		t.Context(), idToken, token(statusAccepted, kindISO14443))
	if err != nil {
		t.Fatal(err)
	}

	limit := func(text string) {
		err := target.LimitTransaction(
			t.Context(), stationID, json.RawMessage(text))
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s: error = %v, want ErrNotSupported", text, err)
		}
	}

	limit(`{"maxCost":null}`)

	csms.answers[listTokens] = ok(noRows)

	limit(costLimit)
}

func TestProvisionAccount(t *testing.T) {
	t.Parallel()

	for account, want := range map[string]error{
		`{"balance":20,"energyTransfer":["DC_BPT"]}`: nil,
		`{"energyTransfer":["DC"]}`:                  control.ErrNotSupported,
		`{"tariff":{}}`:                              control.ErrNotSupported,
	} {
		target, csms := newTarget(t, map[string]answer{
			listTokens: ok(storedRows), listDrivers: ok(oneDriver),
			patchToken: ok(stored),
		})

		card := token(statusAccepted, kindISO14443)
		card.Account = json.RawMessage(account)

		err := target.ProvisionIDToken(t.Context(), idToken, card)
		if !errors.Is(err, want) {
			t.Errorf(wrongError, account, err, want)
		}

		if want == nil && !strings.Contains(
			csms.bodies[patchToken], `"prepaidBalanceCents":2000`) {
			t.Errorf("token = %s, want 2000 cents", csms.bodies[patchToken])
		}
	}
}

// The onboarding status of a station gives the answer to its BootNotification.
func TestSetBootNotification(t *testing.T) {
	t.Parallel()

	for status, calls := range map[string][]string{
		"Accepted": {listStations, approve},
		"Pending":  {listStations, block, unblock},
		"Rejected": {listStations, block},
	} {
		target, csms := newTarget(t, map[string]answer{
			listStations: stations("pending", protocol16), block: ok(stored),
			unblock: ok(stored), approve: ok(stored),
		})

		err := target.SetBootNotification(t.Context(), stationID,
			control.BootNotification{
				Status:   ocpp16types.RegistrationStatus(status),
				Interval: nil,
			})
		if err != nil {
			t.Fatal(err)
		}

		csms.check(t, calls...)
	}
}

// EVtivity must be able to read the address of the code.
func TestScanFaultyQRCodeAddress(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		checkCode: ok(refusedCode),
	})

	err := target.ScanQRCode(
		t.Context(), "CP 01", scan(control.QRCodeFaultWrongTOTP))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(csms.bodies[checkCode], "/qr/CP%2001/1/") {
		t.Errorf("code = %s, want an escaped station", csms.bodies[checkCode])
	}
}
