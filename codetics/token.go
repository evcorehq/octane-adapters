package codetics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// anyType is the type of a token that has none in OCPP 1.6.
const anyType = "*"

// groupType is the type of each groupIdToken that the CSMS sends.
const groupType = "Central"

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
	// EnergyTransfer are the energy transfer modes that the driver may use.
	EnergyTransfer []string `json:"energyTransfer"`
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

	if token.GroupType != "" && token.GroupType != groupType {
		return fmt.Errorf("%w: the CSMS sends each group with the type %s",
			control.ErrNotSupported, groupType)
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

	err := csms.DecodeKnown(content, &driver)
	if err != nil {
		return fmt.Errorf("account of a driver: %w", err)
	}

	// The CSMS allows bidirectional charging to each driver or to none
	// (ALLOW_BIDIRECTIONAL). The adapter expects the first.
	if driver.EnergyTransfer != nil && !slices.ContainsFunc(
		driver.EnergyTransfer, func(mode string) bool {
			return strings.HasSuffix(mode, "_BPT")
		}) {
		return fmt.Errorf("%w: the CSMS allows a driver each energy "+
			"transfer mode", control.ErrNotSupported)
	}

	token.PrepaidBalance = driver.Balance

	if driver.Tariff == nil {
		return nil
	}

	return t.addTariff(ctx, driver.Tariff, token)
}

// addTariff stores the tariff of a driver, and adds it to token.
func (t *Target) addTariff(
	ctx context.Context,
	content json.RawMessage,
	token *idToken,
) error {
	var tariff struct {
		TariffID string `json:"tariffId"`
	}

	err := json.Unmarshal(content, &tariff)
	if err != nil || tariff.TariffID == "" {
		return fmt.Errorf("%w: a tariff without a tariffId",
			control.ErrNotSupported)
	}

	token.TariffID = tariff.TariffID

	// Only a station that calculates the cost gets the tariff.
	if stationID, ok := t.last.Load().(string); ok {
		err = t.setCostMode(ctx, stationID, costLocal)
		if err != nil {
			return err
		}
	}

	return t.send(ctx, http.MethodPut,
		"/tariffs/"+url.PathEscape(tariff.TariffID), content, nil)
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
