package evtivity

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octane-adapters/control"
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

	return t.updateTokens(ctx, rows, fields)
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

	for _, row := range rows {
		_, err = t.call(ctx, http.MethodPatch, tokenPath(row), fields, nil)
		if err != nil {
			return fmt.Errorf("update the token: %w", err)
		}
	}

	return nil
}

// tokenFields are the members of a token that give it its status.
func tokenFields(token control.IDToken) (map[string]any, error) {
	if token.GroupID != "" || token.Account != nil {
		return nil, fmt.Errorf("%w: EVtivity has no API for the group or the "+
			"account of a token", control.ErrNotSupported)
	}

	statuses := []string{
		statusAccepted, statusBlocked, statusExpired, statusInvalid,
	}
	if !slices.Contains(statuses, token.Status) {
		return nil, fmt.Errorf("%w: a token with status %s",
			control.ErrNotSupported, token.Status)
	}

	fields := map[string]any{
		"isActive":  token.Status != statusBlocked,
		"expiresAt": expiry(token.Status, token.ExpiryDate),
	}

	return fields, nil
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
