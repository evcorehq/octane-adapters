package evtivity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
)

// The statuses that EVtivity can answer for a token of its own.
const (
	statusAccepted = "Accepted"
	statusBlocked  = "Blocked"
	statusExpired  = "Expired"
	statusInvalid  = "Invalid"
)

const (
	// typeCard is the type of an id token without a type: an RFID card.
	typeCard = "ISO14443"
	// longAgo is how long an expired token without a date has been expired.
	longAgo = 24 * time.Hour
	// driverEmail names the driver of the accepted tokens.
	driverEmail = "octane@example.com"
)

// tokenRow is a row of the token list.
type tokenRow struct {
	ID        string `json:"id"`
	IDToken   string `json:"idToken"`
	TokenType string `json:"tokenType"`
	// PrepaidBalanceCents is nil for a card that is not prepaid.
	PrepaidBalanceCents *int `json:"prepaidBalanceCents"`
}

// ProvisionIDToken stores the id token. EVtivity stores no status: a blocked
// token is an inactive one, an expired token has a date in the past, and an
// invalid token does not exist.
//
// A token of OCPP 1.6 has no type, and EVtivity looks at each token with the
// same text. So all of them get the status.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	fields, err := tokenFields(token)
	if err != nil {
		return err
	}

	rows, err := t.findTokens(ctx, idToken, token.Type)
	if err != nil {
		return err
	}

	if token.Status == statusInvalid {
		return t.deleteTokens(ctx, rows)
	}

	if rows == nil {
		rows, err = t.createToken(ctx, idToken, token.Type)
		if err != nil {
			return err
		}
	}

	err = t.updateTokens(ctx, rows, fields)
	if err != nil {
		return err
	}

	t.mu.Lock()
	t.last = lastToken{text: idToken, kind: token.Type}
	t.mu.Unlock()

	return nil
}

// lastToken is an id token with its type.
type lastToken struct{ text, kind string }

// account is what EVtivity can keep about the driver of a token.
type account struct {
	// Balance is the credit of a prepaid card, in the currency.
	Balance json.Number `json:"balance"`
	// EnergyTransfer are the energy transfer modes that the driver may use.
	EnergyTransfer []string `json:"energyTransfer"`
}

// readAccount returns the account of a token. EVtivity gives a tariff an id of
// its own, and has no list of allowed energy transfer modes: it allows each
// one. So only a list that has a mode of bidirectional charging is true for it.
func readAccount(data json.RawMessage) (account, error) {
	var read account

	if data == nil {
		return read, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&read)
	if err != nil {
		return account{}, fmt.Errorf("%w: EVtivity cannot store the account "+
			"%s: %w", control.ErrNotSupported, data, err)
	}

	bidirectional := func(mode string) bool {
		return strings.HasSuffix(mode, "_BPT")
	}

	if read.EnergyTransfer != nil &&
		!slices.ContainsFunc(read.EnergyTransfer, bidirectional) {
		return account{}, fmt.Errorf("%w: EVtivity allows a driver each "+
			"energy transfer mode", control.ErrNotSupported)
	}

	return read, nil
}

// maxSessions is the highest number of transactions at the same time that
// EVtivity takes for a token. A story can leave one open.
const maxSessions = 100

// centsPerUnit is how many cents a unit of the currency has.
const centsPerUnit = 100

// maxCents is the largest amount: a float64 has each integer up to it.
const maxCents = 1 << 53

// cents returns an amount in the currency in cents, or nil without one.
func cents(amount json.Number) (*int64, error) {
	if amount == "" {
		return nil, nil //nolint:nilnil // null is the value of the API
	}

	value, err := amount.Float64()
	if err != nil {
		return nil, fmt.Errorf("%w: the amount %s: %w",
			control.ErrNotSupported, amount, err)
	}

	rounded := math.Round(value * centsPerUnit)
	if math.Abs(rounded) > maxCents {
		return nil, fmt.Errorf("%w: the amount %s is too large",
			control.ErrNotSupported, amount)
	}

	whole := int64(rounded)

	return &whole, nil
}

// updateTokens gives the tokens the fields and the driver.
func (t *Target) updateTokens(
	ctx context.Context,
	rows []tokenRow,
	fields map[string]any,
) error {
	driver, err := t.driver(ctx)
	if err != nil {
		return err
	}

	fields["driverId"] = driver
	fields["concurrentSessionLimit"] = maxSessions

	for _, row := range rows {
		// EVtivity changes a balance only for a client that knows the old one.
		fields["expectedPrepaidBalanceCents"] = row.PrepaidBalanceCents

		_, err = t.call(ctx, http.MethodPatch, tokenPath(row), fields, nil)
		if err != nil {
			return fmt.Errorf("update the token: %w", err)
		}
	}

	return nil
}

// tokenFields are the members of a token with its status and its credit.
func tokenFields(token control.IDToken) (map[string]any, error) {
	if token.GroupID != "" {
		return nil, fmt.Errorf("%w: EVtivity has no group of a token",
			control.ErrNotSupported)
	}

	statuses := []string{
		statusAccepted, statusBlocked, statusExpired, statusInvalid,
	}
	if !slices.Contains(statuses, token.Status) {
		return nil, fmt.Errorf("%w: a token with status %s",
			control.ErrNotSupported, token.Status)
	}

	account, err := readAccount(token.Account)
	if err != nil {
		return nil, err
	}

	balance, err := cents(account.Balance)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"isActive":            token.Status != statusBlocked,
		"expiresAt":           expiry(token.Status, token.ExpiryDate),
		"prepaidBalanceCents": balance,
	}, nil
}

// expiry returns the expiry date of a token, or nil for none.
func expiry(status string, date *ocpp16types.DateTime) any {
	switch {
	case date != nil:
		return date.String()
	case status == statusExpired:
		return time.Now().Add(-longAgo).UTC().Format(time.RFC3339)
	default:
		return nil
	}
}

// findTokens returns the tokens with the text, of the type or, when kind is
// empty, of each type.
func (t *Target) findTokens(
	ctx context.Context,
	idToken, kind string,
) ([]tokenRow, error) {
	rows, err := find(ctx, t, "/v1/tokens", idToken, func(row tokenRow) bool {
		return row.IDToken == idToken && (kind == "" || row.TokenType == kind)
	})
	if err != nil {
		return nil, fmt.Errorf("find the token: %w", err)
	}

	return rows, nil
}

func tokenPath(row tokenRow) string {
	return "/v1/tokens/" + url.PathEscape(row.ID)
}

func (t *Target) deleteTokens(ctx context.Context, rows []tokenRow) error {
	for _, row := range rows {
		_, err := t.call(ctx, http.MethodDelete, tokenPath(row), nil, nil)
		if unless(err, codeTokenNotFound) != nil {
			return fmt.Errorf("delete the token: %w", err)
		}
	}

	return nil
}

func (t *Target) createToken(
	ctx context.Context,
	idToken, kind string,
) ([]tokenRow, error) {
	if kind == "" {
		kind = typeCard
	}

	var row tokenRow

	_, err := t.call(ctx, http.MethodPost, "/v1/tokens",
		map[string]string{"idToken": idToken, "tokenType": kind}, &row)
	if err != nil {
		return nil, fmt.Errorf("create the token: %w", err)
	}

	return []tokenRow{row}, nil
}

// driverRow is a row of the driver list.
type driverRow struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// driver returns the id of the driver of the accepted tokens, and makes the
// driver when it is absent.
func (t *Target) driver(ctx context.Context) (string, error) {
	rows, err := find(ctx, t, "/v1/drivers", driverEmail,
		func(row driverRow) bool { return row.Email == driverEmail })
	if err != nil {
		return "", fmt.Errorf("find the driver: %w", err)
	}

	for _, row := range rows {
		return row.ID, nil
	}

	var row driverRow

	_, err = t.call(ctx, http.MethodPost, "/v1/drivers", map[string]string{
		"firstName": "Octane", "lastName": "Test", "email": driverEmail,
	}, &row)
	if err != nil {
		return "", fmt.Errorf("create the driver: %w", err)
	}

	return row.ID, nil
}
