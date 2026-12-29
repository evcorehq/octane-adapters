package evtivity

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// The one connector of an EVSE that the adapter makes.
const (
	connectorType  = "CCS2"
	connectorPower = 50
	connectorOne   = 1
)

// oneLimit is how many limits of a transaction EVtivity can keep.
const oneLimit = 1

// notSet is the value of a field without a value.
const notSet = 0

// payment is a payment at a terminal (Octane ADR 0031).
type payment struct {
	CardLast4Digits string        `json:"cardLast4Digits"`
	Limit           paymentLimits `json:"limit"`
	EVSEID          int           `json:"evseId"`
}

// paymentLimits are limits of a transaction: in the currency, in Wh and in
// seconds.
type paymentLimits struct {
	MaxCost   json.Number `json:"maxCost"`
	MaxEnergy json.Number `json:"maxEnergy"`
	MaxTime   int         `json:"maxTime"`
}

// Pay reports an authorized payment to EVtivity, as the provider of a payment
// terminal does.
func (t *Target) Pay(
	ctx context.Context,
	stationID string,
	data json.RawMessage,
) error {
	var paid payment

	err := csms.DecodeKnown(data, &paid)
	if err != nil {
		return fmt.Errorf("payment: %w", err)
	}

	return t.report(ctx, stationID, paid)
}

// ScanQRCode reports the payment on the web page behind a valid QR code, as the
// provider of the page does. EVtivity checks a code with a fault itself.
func (t *Target) ScanQRCode(
	ctx context.Context,
	stationID string,
	code control.QRCode,
) error {
	if code.Fault != "" {
		return t.scanFaulty(ctx, stationID, code)
	}

	return t.report(ctx, stationID, payment{
		CardLast4Digits: "", EVSEID: code.EVSEID,
		Limit: paymentLimits{
			MaxCost: code.MaxCost, MaxEnergy: code.MaxEnergy,
			MaxTime: code.MaxTime,
		},
	})
}

// scanFaulty opens the address of a QR code that EVtivity has to refuse.
func (t *Target) scanFaulty(
	ctx context.Context,
	stationID string,
	code control.QRCode,
) error {
	station := url.PathEscape(stationID) + "/"
	if code.Fault == control.QRCodeFaultNoStation {
		station = ""
	}

	var answer struct {
		Valid bool `json:"valid"`
	}

	_, err := t.call(ctx, http.MethodPost, "/v1/portal/guest/qr/validate",
		map[string]string{"url": fmt.Sprintf("%s/qr/%s%d/%s/1",
			t.cfg.APIURL, station, code.EVSEID, "wrongcode")}, &answer)
	if err != nil {
		return fmt.Errorf("open the address of the QR code: %w", err)
	}

	if answer.Valid {
		return fmt.Errorf("%w: EVtivity takes a QR code with the fault %s",
			control.ErrCSMSRefused, code.Fault)
	}

	return nil
}

// report reports an authorized payment. EVtivity then starts the transaction,
// and answers only when the station has answered.
func (t *Target) report(
	ctx context.Context,
	stationID string,
	paid payment,
) error {
	cost, err := cents(paid.Limit.MaxCost)
	if err != nil {
		return err
	}

	err = t.addEVSE(ctx, stationID, paid.EVSEID)
	if err != nil {
		return err
	}

	body := map[string]any{
		"stationId": stationID, "evseId": paid.EVSEID, "pspRef": rand.Text(),
	}
	if paid.CardLast4Digits != "" {
		body["cardLast4Digits"] = paid.CardLast4Digits
	}

	if cost != nil {
		body["maxCostCents"] = cost
	}

	if paid.Limit.MaxEnergy != "" {
		body["maxEnergyWh"] = paid.Limit.MaxEnergy
	}

	if paid.Limit.MaxTime != notSet {
		body["maxTimeSeconds"] = paid.Limit.MaxTime
	}

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			_, err := t.call(
				ctx, http.MethodPost, "/v1/ad-hoc-payments", body, nil)

			return err
		},
		func(err error) { t.cfg.CommandDone(stationID, "payment", err) },
	)
	if err != nil {
		return fmt.Errorf("report the payment: %w", err)
	}

	return nil
}

// addEVSE adds the EVSE to the station, unless EVtivity knows it: a station can
// also report its EVSEs itself.
func (t *Target) addEVSE(
	ctx context.Context,
	stationID string,
	evse int,
) error {
	row, err := t.findStation(ctx, stationID)
	if err != nil {
		return err
	}

	_, err = t.call(ctx, http.MethodPost, stationPath(row)+"/evses",
		map[string]any{
			"evseId": evse,
			"connectors": []map[string]any{{
				"connectorId": connectorOne, "connectorType": connectorType,
				"maxPowerKw": connectorPower,
			}},
		}, nil)
	if unless(err, codeEVSEExists) != nil {
		return fmt.Errorf("add the EVSE: %w", err)
	}

	return nil
}

// LimitTransaction sets a limit in the currency. EVtivity has it as the credit
// of a prepaid card, so the limit goes to the token that was provisioned last.
func (t *Target) LimitTransaction(
	ctx context.Context,
	_ string,
	data json.RawMessage,
) error {
	limits := map[string]json.Number{}

	err := decode(data, &limits)
	if err != nil {
		return err
	}

	cost := limits["maxCost"]
	if cost == "" || len(limits) != oneLimit {
		return fmt.Errorf("%w: EVtivity limits only the cost of the "+
			"transaction of a token", control.ErrNotSupported)
	}

	t.mu.Lock()
	last := t.last
	t.mu.Unlock()

	if last.text == "" {
		return fmt.Errorf("%w: a limit without a token",
			control.ErrNotSupported)
	}

	rows, err := t.findTokens(ctx, last.text, last.kind)
	if err != nil {
		return err
	}

	if rows == nil {
		return fmt.Errorf("%w: the token %s does not exist any more",
			control.ErrNotSupported, last.text)
	}

	balance, err := cents(cost)
	if err != nil {
		return err
	}

	return t.updateTokens(ctx, rows, map[string]any{
		"prepaidBalanceCents": balance,
	})
}
