package codetics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/evcorehq/octane-adapters/control"
)

// anyType is the type of a token that has none in OCPP 1.6.
const anyType = "*"

// idToken is a token of the API.
//
//nolint:tagliatelle // the names of the API
type idToken struct {
	IDToken        string      `json:"id_token"`
	TokenType      string      `json:"token_type"`
	Status         string      `json:"status"`
	ExpiresAt      string      `json:"expires_at,omitempty"`
	GroupID        string      `json:"group_id,omitempty"`
	TariffID       string      `json:"tariff_id,omitempty"`
	PrepaidBalance json.Number `json:"prepaid_balance,omitempty"`
}

// account is what the contract says about a driver (Octane ADR 0031).
type account struct {
	Balance json.Number     `json:"balance"`
	Tariff  json.RawMessage `json:"tariff"`
}

// ProvisionIDToken stores the id token, and replaces the one with the same id
// and type.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	tokenID string,
	token control.IDToken,
) error {
	if !isTokenStatus(token.Status) {
		return fmt.Errorf("%w: an id token with status %s",
			control.ErrNotSupported, token.Status)
	}

	body := idToken{
		IDToken: tokenID, TokenType: cmp.Or(token.Type, anyType),
		Status: token.Status, ExpiresAt: "", GroupID: token.GroupID,
		TariffID: "", PrepaidBalance: "",
	}
	if token.ExpiryDate != nil {
		body.ExpiresAt = token.ExpiryDate.String()
	}

	if token.Account != nil {
		err := t.addAccount(ctx, token.Account, &body)
		if err != nil {
			return err
		}
	}

	return t.send(ctx, http.MethodPut, "/id-tokens", body, nil)
}

// addAccount stores the tariff of the driver, and adds it and the balance to
// the token.
func (t *Target) addAccount(
	ctx context.Context,
	content json.RawMessage,
	token *idToken,
) error {
	var driver account

	err := decodeKnown(content, &driver)
	if err != nil {
		return fmt.Errorf("account of a driver: %w", err)
	}

	token.PrepaidBalance = driver.Balance

	if driver.Tariff == nil {
		return nil
	}

	var tariff struct {
		TariffID string `json:"tariffId"`
	}

	err = json.Unmarshal(driver.Tariff, &tariff)
	if err != nil || tariff.TariffID == "" {
		return fmt.Errorf("%w: a tariff without a tariffId",
			control.ErrNotSupported)
	}

	token.TariffID = tariff.TariffID

	return t.send(ctx, http.MethodPut,
		"/tariffs/"+url.PathEscape(tariff.TariffID), driver.Tariff, nil)
}

// isTokenStatus reports whether the CSMS can store the status of a token.
func isTokenStatus(status string) bool {
	switch status {
	case "Accepted", "Blocked", "Expired", "Invalid":
		return true
	default:
		return false
	}
}
