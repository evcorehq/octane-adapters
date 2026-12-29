//go:build !unit && !integration

package citrineos_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/citrineos"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	actionStart = "/evdriver/requestStartTransaction"
	openCode    = "/evdriver/webpayment/initiate"

	costLimit   = `{"maxCost":10}`
	energyLimit = `{"maxEnergy":10000}`
)

// CitrineOS has no API for some steps of OCPP 2.1.
func TestOperationsWithoutAnAPI(t *testing.T) {
	t.Parallel()

	target := newTarget(t, newFake())
	ctx := t.Context()
	tariff := tokenInfo(statusAccepted, "")
	tariff.Account = json.RawMessage(`{"tariff":{}}`)
	oneWay := tokenInfo(statusAccepted, "")
	oneWay.Account = json.RawMessage(`{"energyTransfer":["DC"]}`)

	for name, err := range map[string]error{
		"limit without a token": target.LimitTransaction(
			ctx, stationID, json.RawMessage(costLimit)),
		"limit of the energy": target.LimitTransaction(
			ctx, stationID, json.RawMessage(energyLimit)),
		"profiles": target.ProvideChargingProfiles(ctx, stationID, true),
		"tariff":   target.ProvisionIDToken(ctx, childTag, tariff),
		"one way":  target.ProvisionIDToken(ctx, childTag, oneWay),
	} {
		if !errors.Is(err, control.ErrNotSupported) {
			t.Errorf("%s: error = %v, want ErrNotSupported", name, err)
		}
	}
}

// paidTarget returns a Target with a station of OCPP 2.1, and its fake.
func paidTarget(t *testing.T) (*citrineos.Target, *fakeCitrine) {
	t.Helper()

	fake := newFake()
	fake.restBody = successBody
	target := newTarget(t, fake)

	err := target.RegisterStation(t.Context(), stationID,
		versioned(control.Version21, profileNone, nil))
	if err != nil {
		t.Fatal(err)
	}

	return target, fake
}

// checkStart checks the last request: a remote start with a payment.
func checkStart(
	t *testing.T,
	name string,
	fake *fakeCitrine,
	want ...string,
) {
	t.Helper()

	last := fake.last()

	for _, part := range append(want, `"type":"DirectPayment"`) {
		if !strings.Contains(string(last.raw), part) {
			t.Errorf("%s: %s %s, want %s", name, last.line, last.raw, part)
		}
	}

	if !strings.Contains(last.line, actionStart) {
		t.Errorf("%s: request = %s, want %s", name, last.line, actionStart)
	}
}

// CitrineOS takes the limit of a payment in customData.
func TestPay(t *testing.T) {
	t.Parallel()

	target, fake := paidTarget(t)

	err := target.Pay(t.Context(), stationID, json.RawMessage(
		`{"evseId":1,"cardLast4Digits":"1234","limit":`+costLimit+`}`))
	if err != nil {
		t.Fatal(err)
	}

	checkStart(t, "payment", fake, `"transactionLimit":`+costLimit,
		`"additionalIdToken":"1234"`, `"evseId":1`)

	err = target.Pay(t.Context(), stationID,
		json.RawMessage(`{"evseId":1,"tip":5}`))
	if !errors.Is(err, control.ErrNotSupported) {
		t.Errorf("unknown field: error = %v, want ErrNotSupported", err)
	}
}

func TestScanQRCode(t *testing.T) {
	t.Parallel()

	target, fake := paidTarget(t)
	code := control.QRCode{
		EVSEID: oneRequest, Fault: "", MaxEnergy: "10000", MaxCost: "10",
		MaxTime: bootInterval,
	}

	err := target.ScanQRCode(t.Context(), stationID, code)
	if err != nil {
		t.Fatal(err)
	}

	checkStart(t, "QR code", fake, `"evseId":1`)

	var opened string

	for _, sent := range fake.exchanges {
		if strings.Contains(sent.line, openCode) {
			opened = string(sent.raw)
		}
	}

	for _, part := range []string{
		`"maxCost":10`, `"maxEnergy":10000`, `"maxTime":300`,
		`"identifier":"CP01"`, `"totp":"`,
	} {
		if !strings.Contains(opened, part) {
			t.Errorf("code = %s, want %s", opened, part)
		}
	}
}

// CitrineOS refuses a QR code with a fault, so no transaction starts.
func TestScanFaultyQRCode(t *testing.T) {
	t.Parallel()

	for fault, want := range map[string]string{
		control.QRCodeFaultWrongTOTP: `"totp":"wrong-00"`,
		control.QRCodeFaultNoStation: `"identifier":""`,
	} {
		target, fake := paidTarget(t)
		fake.refused = refusal{
			path: openCode, status: http.StatusBadRequest, body: "",
		}

		err := target.ScanQRCode(t.Context(), stationID,
			control.QRCode{
				EVSEID: oneRequest, Fault: fault, MaxEnergy: "", MaxCost: "",
				MaxTime: notSet,
			})
		if err != nil {
			t.Fatal(err)
		}

		last := fake.last()
		if !strings.Contains(last.line, openCode) ||
			!strings.Contains(string(last.raw), want) {
			t.Errorf("%s: %s %s, want %s", fault, last.line, last.raw, want)
		}
	}
}

// CitrineOS answers a code without a station with the status 503, which stands
// for a server that is down too. Only the answer of CitrineOS is a refusal.
func TestScanQRCodeUnavailable(t *testing.T) {
	t.Parallel()

	const body = `{"error":"Protocol of  station is unknown; ` +
		`it must connect before this operation"}`

	for _, test := range []struct {
		body   string
		status int
		want   error
	}{
		{body: body, status: http.StatusServiceUnavailable, want: nil},
		{
			body: "no server", status: http.StatusServiceUnavailable,
			want: control.ErrCSMSRefused,
		},
		{
			body: "wrong token", status: http.StatusUnauthorized,
			want: control.ErrCSMSRefused,
		},
		{
			body: body, status: http.StatusBadGateway,
			want: control.ErrCSMSRefused,
		},
	} {
		target, fake := paidTarget(t)
		fake.refused = refusal{
			path: openCode, status: test.status, body: test.body,
		}

		err := target.ScanQRCode(t.Context(), stationID,
			control.QRCode{
				EVSEID: oneRequest, Fault: control.QRCodeFaultNoStation,
				MaxEnergy: "", MaxCost: "", MaxTime: notSet,
			})
		if !errors.Is(err, test.want) {
			t.Errorf("%d %s: error = %v, want %v",
				test.status, test.body, err, test.want)
		}
	}
}

// A limit goes to the transaction that runs. Without one, a limit of the cost
// goes to the token that was provisioned last.
func TestLimitTransaction(t *testing.T) {
	t.Parallel()

	target, fake := paidTarget(t)

	err := target.ProvisionIDToken(
		t.Context(), childTag, tokenInfo(statusAccepted, ""))
	if err != nil {
		t.Fatal(err)
	}

	err = target.LimitTransaction(
		t.Context(), stationID, json.RawMessage(`{"maxCost":null}`))
	if !errors.Is(err, control.ErrNotSupported) {
		t.Errorf("no amount: error = %v, want ErrNotSupported", err)
	}

	checkLimit(t, target, fake, costLimit,
		"update_Authorizations_by_pk", `"prepaidBalance":10`)

	fake.graphQL = func(req graphQLRequest) string {
		if strings.Contains(req.Query, "rows: Transactions") {
			return `{"data":{"rows":[{"id":7}]}}`
		}

		return fake.defaultGraphQL(req)
	}

	checkLimit(t, target, fake, energyLimit,
		"update_Transactions(", `"transactionLimit":`+energyLimit)
}

// checkLimit sets the limit, and checks the last mutation.
func checkLimit(
	t *testing.T,
	target *citrineos.Target,
	fake *fakeCitrine,
	limit, mutation, part string,
) {
	t.Helper()

	err := target.LimitTransaction(
		t.Context(), stationID, json.RawMessage(limit))
	if err != nil {
		t.Fatal(err)
	}

	last := fake.last()
	if !strings.Contains(last.query(), mutation) ||
		!strings.Contains(string(last.raw), part) {
		t.Errorf("request = %s, want %s with %s", last.raw, mutation, part)
	}
}

// A balance makes the token a prepaid one.
func TestProvisionPrepaidToken(t *testing.T) {
	t.Parallel()

	target, fake := paidTarget(t)
	token := tokenInfo(statusAccepted, "")
	token.Account = json.RawMessage(
		`{"balance":20,"energyTransfer":["DC_BPT"]}`)

	err := target.ProvisionIDToken(t.Context(), childTag, token)
	if err != nil {
		t.Fatal(err)
	}

	stored := string(fake.last().raw)
	if !strings.Contains(stored, `"isPrepaid":true`) ||
		!strings.Contains(stored, `"prepaidBalance":20`) {
		t.Errorf("token = %s, want a prepaid one", stored)
	}
}
