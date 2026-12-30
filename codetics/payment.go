package codetics

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// noLimit is the time limit of a QR code without one.
const noLimit = 0

// directPayment is the type of the id token of a payment.
const directPayment = "DirectPayment"

// payment is a payment at a terminal (Octane ADR 0031).
type payment struct {
	CardLast4Digits string           `json:"cardLast4Digits"`
	Limit           transactionLimit `json:"limit"`
	EVSEID          int              `json:"evseId"`
}

// remoteStart is the command that starts the transaction of a payment.
//
//nolint:tagliatelle // the names of the API
type remoteStart struct {
	Token          string           `json:"id_token"`
	TokenType      string           `json:"id_token_type"`
	AdditionalInfo []additionalInfo `json:"additional_info,omitempty"`
	Limits         limits           `json:"limits"`
	EVSEID         int              `json:"evse_id"`
}

// additionalInfo is an AdditionalInfoType of OCPP 2.1.
type additionalInfo struct {
	Token string `json:"additionalIdToken"`
	Type  string `json:"type"`
}

// Pay does what the provider of a payment terminal does: it asks the CSMS to
// start the transaction with the limits of the payment.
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

	return t.startPaid(ctx, stationID, paid)
}

// ScanQRCode does what the web page behind a QR code does. The CSMS checks a
// code with a fault, and after a valid one the page starts the transaction.
//
// The CSMS learns the secret of the codes only from a station that reports it,
// which the station of Octane does not. So a valid code goes to no check.
func (t *Target) ScanQRCode(
	ctx context.Context,
	stationID string,
	code control.QRCode,
) error {
	if code.Fault == "" {
		return t.startPaid(ctx, stationID, payment{
			CardLast4Digits: "", EVSEID: code.EVSEID,
			Limit: transactionLimit{
				MaxCost: code.MaxCost, MaxEnergy: code.MaxEnergy,
				MaxTime: seconds(code.MaxTime), MaxSoC: "",
			},
		})
	}

	station := url.PathEscape(stationID)
	if code.Fault == control.QRCodeFaultNoStation {
		station = ""
	}

	err := t.send(ctx, http.MethodPost, "/payments/qr/validate",
		map[string]string{"url": fmt.Sprintf(
			"https://csms/qr/%s/%d?totp=wrong-00", station, code.EVSEID)}, nil)
	if errors.Is(err, errInvalidRequest) {
		return nil
	}

	if err != nil {
		return err
	}

	return fmt.Errorf("%w: the CSMS takes a QR code with the fault %s",
		control.ErrCSMSRefused, code.Fault)
}

// seconds returns a limit of the time, or "" for none.
func seconds(limit int) json.Number {
	if limit == noLimit {
		return ""
	}

	return json.Number(strconv.Itoa(limit))
}

// startPaid asks the CSMS to start the transaction of a payment.
func (t *Target) startPaid(
	ctx context.Context,
	stationID string,
	paid payment,
) error {
	start := remoteStart{
		Token: rand.Text(), TokenType: directPayment, AdditionalInfo: nil,
		Limits: limits(paid.Limit), EVSEID: paid.EVSEID,
	}
	if paid.CardLast4Digits != "" {
		start.AdditionalInfo = []additionalInfo{
			{Token: paid.CardLast4Digits, Type: "CardLast4Digits"},
		}
	}

	return t.command(ctx, stationID, "remote-start",
		func(ctx context.Context) error {
			return t.send(ctx, http.MethodPost,
				stationPath(stationID)+"/commands/remote-start", start, nil)
		})
}

// The cost modes of a station.
const (
	// costCentral is the mode in which the CSMS calculates the cost.
	costCentral = "Central"
	// costLocal is the mode in which the station calculates the cost.
	costLocal = "Local"
)

// setCostMode sets who calculates the cost at the station, unless the
// configuration has one mode for each station.
func (t *Target) setCostMode(
	ctx context.Context,
	stationID, mode string,
) error {
	if t.cfg.CostMode != "" {
		return nil
	}

	return t.send(ctx, http.MethodPatch, stationPath(stationID),
		map[string]string{"cost_mode": mode}, nil)
}
