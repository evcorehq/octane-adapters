package citrineos

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// directPayment is the type of the id token of a payment.
const directPayment = "DirectPayment"

// The configuration of the QR codes (OCPP 2.1 use case C25).
const (
	codeCharacters = "0123456789abcdefghijklmnopqrstuvwxyz" +
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	codeLength   = 8
	codeValidity = time.Minute
	codeSecret   = "octane-rig-shared-secret-of-qr-codes"
	// wrongCode has a character that no code has.
	wrongCode = "wrong-00"
)

const (
	// lowNibble gives the last four bits of a byte.
	lowNibble = 0x0f
	// last is how far the last byte is from the end.
	last     = 1
	notSet   = 0
	oneLimit = 1
)

// payment is a payment at a terminal (Octane ADR 0031).
type payment struct {
	Limit           map[string]json.Number `json:"limit"`
	CardLast4Digits string                 `json:"cardLast4Digits"`
	EVSEID          int                    `json:"evseId"`
}

// Pay does what the provider of a payment terminal does: it stores the payment
// as an id token, and asks CitrineOS to start the transaction with its limit.
func (t *Target) Pay(
	ctx context.Context,
	stationID string,
	data json.RawMessage,
) error {
	var paid payment

	err := csms.DecodeKnown(data, &paid)
	if err != nil {
		return fmt.Errorf("citrineos: decode the payment: %w", err)
	}

	return t.startPaid(ctx, stationID, paid)
}

// ScanQRCode opens the address of the QR code, and then does what the web page
// behind it does after a payment. CitrineOS checks the one-time password.
func (t *Target) ScanQRCode(
	ctx context.Context,
	stationID string,
	code control.QRCode,
) error {
	for name, value := range map[string]string{
		"SharedSecret": codeSecret,
		"Length":       strconv.Itoa(codeLength),
		"ValidityTime": strconv.Itoa(int(codeValidity.Seconds())),
	} {
		err := t.setVariable(ctx, stationID, "WebPaymentsCtrlr", name, value)
		if err != nil {
			return err
		}
	}

	open := t.openedCode(stationID, code)

	const path = "/evdriver/webpayment/initiate"

	status, answer, err := t.rest(
		ctx, http.MethodPost, path, url.Values{}, open)
	if err != nil {
		return err
	}

	// CitrineOS refused the code, so there is no page to pay on.
	if code.Fault != "" && refusedCode(status, answer) {
		return nil
	}

	err = checkStatus(http.MethodPost, path, status, answer)
	if err != nil {
		return err
	}

	return t.startPaid(ctx, stationID, payment{
		Limit: nil, CardLast4Digits: "", EVSEID: code.EVSEID,
	})
}

// noStation is in the answer of CitrineOS to a code without a station. The
// status is 503, which a server that is down sends too, so the status is not
// enough.
const noStation = "it must connect before this operation"

// refusedCode reports whether the answer says that the code is not valid. An
// answer about the token of the adapter says nothing about the code.
func refusedCode(status int, answer []byte) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return false
	case http.StatusServiceUnavailable:
		return bytes.Contains(answer, []byte(noStation))
	default:
		return status >= http.StatusBadRequest &&
			status < http.StatusInternalServerError
	}
}

// openedCode is what the address in the QR code tells CitrineOS.
func (t *Target) openedCode(
	stationID string,
	code control.QRCode,
) map[string]any {
	open := map[string]any{
		"identifier": stationID, "evseId": code.EVSEID,
		"totp": oneTimePassword(t.now()), fieldTenantID: t.cfg.TenantID,
	}

	switch code.Fault {
	case control.QRCodeFaultWrongTOTP:
		open["totp"] = wrongCode
	case control.QRCodeFaultNoStation:
		open["identifier"] = ""
	default:
	}

	for name, limit := range codeLimits(code) {
		open[name] = limit
	}

	return open
}

// codeLimits returns the limits in the QR code.
func codeLimits(code control.QRCode) map[string]json.Number {
	limits := map[string]json.Number{}

	if code.MaxCost != "" {
		limits["maxCost"] = code.MaxCost
	}

	if code.MaxEnergy != "" {
		limits["maxEnergy"] = code.MaxEnergy
	}

	if code.MaxTime != notSet {
		limits["maxTime"] = json.Number(strconv.Itoa(code.MaxTime))
	}

	return limits
}

// oneTimePassword is the password in a QR code: "TOTP algorithm, version 1" of
// OCPP 2.1 use case C25.
func oneTimePassword(now time.Time) string {
	interval := now.Unix() / int64(codeValidity.Seconds())

	mac := hmac.New(sha256.New, []byte(codeSecret))
	//nolint:gosec // the time is after 1970
	_ = binary.Write(mac, binary.BigEndian, uint64(interval))
	sum := mac.Sum(nil)

	offset := int(sum[len(sum)-last] & lowNibble)
	text := make([]byte, codeLength)

	for index := range text {
		value := int(sum[(offset+index)%len(sum)])
		text[index] = codeCharacters[value%len(codeCharacters)]
	}

	return string(text)
}

// startPaid stores the payment as an accepted id token, and asks CitrineOS to
// start the transaction.
func (t *Target) startPaid(
	ctx context.Context,
	stationID string,
	paid payment,
) error {
	reference := rand.Text()

	err := t.insertAuthorization(ctx, reference, map[string]any{
		fieldStatus:             "Accepted",
		columnTokenType:         directPayment,
		"concurrentTransaction": true,
		fieldUpdatedAt:          t.timestamp(),
	})
	if err != nil {
		return err
	}

	startID, err := rand.Int(rand.Reader, big.NewInt(maxStartID))
	if err != nil {
		return fmt.Errorf("citrineos: choose the remoteStartId: %w", err)
	}

	token := map[string]any{varIDToken: reference, "type": directPayment}
	if paid.CardLast4Digits != "" {
		token["additionalInfo"] = []map[string]string{{
			"additionalIdToken": paid.CardLast4Digits,
			"type":              "CardLast4Digits",
		}}
	}

	start := map[string]any{
		"evseId": paid.EVSEID, "remoteStartId": startID, varIDToken: token,
	}

	// CitrineOS takes the limit of a remote start in this member.
	if len(paid.Limit) > notSet {
		start["customData"] = map[string]any{
			"vendorId": "org.citrineos", "transactionLimit": paid.Limit,
		}
	}

	payload, err := json.Marshal(start)
	if err != nil {
		return fmt.Errorf("citrineos: encode the remote start: %w", err)
	}

	return t.SendCommand(ctx, stationID, "RequestStartTransaction", payload)
}

// maxStartID bounds the remoteStartId: OCPP has 32-bit integers.
const maxStartID = 1 << 31

// LimitTransaction sets a limit for the transaction of the station. CitrineOS
// keeps the limit of a transaction that runs. Before that, it knows only a
// limit of the cost: the balance of a prepaid token, so it goes to the token
// that was provisioned last. The contract does not say which driver comes to
// the station, so stories that do this one by one get the right token.
func (t *Target) LimitTransaction(
	ctx context.Context,
	stationID string,
	data json.RawMessage,
) error {
	limits := map[string]json.Number{}

	err := json.Unmarshal(data, &limits)
	if err != nil {
		return fmt.Errorf("citrineos: decode the limit: %w", err)
	}

	transaction, err := t.firstRowID(ctx, selectTransaction,
		map[string]any{varName: stationID, varTenant: t.cfg.TenantID})
	if err != nil {
		return err
	}

	if transaction != noID {
		return t.graphQL(ctx, updateTransaction, map[string]any{
			varID: transaction,
			varObject: map[string]any{
				"transactionLimit": limits, fieldUpdatedAt: t.timestamp(),
			},
		}, nil)
	}

	cost := limits["maxCost"]
	token := t.lastToken()

	if cost == "" || len(limits) != oneLimit || token == "" {
		return fmt.Errorf("%w: before a transaction starts, CitrineOS limits "+
			"only the cost", control.ErrNotSupported)
	}

	rowID, err := t.authorizationRowID(ctx, token)
	if err != nil {
		return err
	}

	return t.graphQL(ctx, updateAuthorization, map[string]any{
		varID: rowID, varObject: map[string]any{
			columnPrepaid: true, columnBalance: cost,
			fieldUpdatedAt: t.timestamp(),
		},
	}, nil)
}
