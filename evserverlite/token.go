package evserverlite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	blocked = "Blocked"
	expired = "Expired"
	invalid = "Invalid"

	// groupType is the type of each groupIdToken that the server sends.
	groupType = "Central"

	tokensPath = "/tokens"
	// longExpired is the expiry date of an Expired token that has none.
	longExpired = "2020-01-01T00:00:00Z"
)

// tokenID has the ids that the server takes for a token and for its group.
var tokenID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,20}$`)

// idToken is a token of the API.
type idToken struct {
	ID        string `json:"uid"`
	ExpiresAt string `json:"expiresAt,omitempty"`
	GroupID   string `json:"parentIdTag,omitempty"`
	Enabled   bool   `json:"enabled"`
}

// ProvisionIDToken stores the id token, and replaces the one with the same id.
// It deletes an Invalid one.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	tag string,
	token control.IDToken,
) error {
	err := checkToken(tag, token, time.Now())
	if err != nil {
		return err
	}

	if token.Status == invalid {
		err = t.send(ctx, http.MethodDelete, tokensPath+"/"+tag, nil, nil)
		if errors.Is(err, errNotFound) {
			return nil
		}

		return err
	}

	body := idToken{
		ID: tag, Enabled: token.Status != blocked, GroupID: token.GroupID,
		ExpiresAt: "",
	}

	switch {
	case token.ExpiryDate != nil:
		body.ExpiresAt = token.ExpiryDate.String()
	case token.Status == expired:
		body.ExpiresAt = longExpired
	default:
	}

	return t.send(ctx, http.MethodPost, tokensPath, body, nil)
}

// checkToken returns an error for a token that the server cannot keep, or that
// it would answer with another status.
func checkToken(tag string, token control.IDToken, now time.Time) error {
	group := token.GroupID

	switch {
	case token.OCPPVersion == control.Version21:
		return fmt.Errorf("%w: the server has no OCPP 2.1",
			control.ErrNotSupported)
	case !tokenID.MatchString(tag), group != "" && !tokenID.MatchString(group):
		return fmt.Errorf("%w: the server takes 1 to 20 letters, digits, "+
			"hyphens and underscores for an id token", control.ErrNotSupported)
	case token.Type == "MacAddress", token.Type == "NoAuthorization",
		token.Account != nil:
		return fmt.Errorf("%w: an id token of this type, or with an account",
			control.ErrNotSupported)
	case token.GroupType != "" && token.GroupType != groupType:
		return fmt.Errorf("%w: the server sends each group with the type %s",
			control.ErrNotSupported, groupType)
	case !keepsStatus(token, now):
		return fmt.Errorf("%w: status %s with these fields",
			control.ErrNotSupported, token.Status)
	default:
		return nil
	}
}

// keepsStatus tells whether the server answers with the status of the token.
func keepsStatus(token control.IDToken, now time.Time) bool {
	past := token.ExpiryDate != nil && token.ExpiryDate.Value().Before(now)

	switch token.Status {
	case accepted:
		return !past
	case blocked:
		return true
	case expired:
		return past || token.ExpiryDate == nil
	case invalid:
		return token.ExpiryDate == nil && token.GroupID == ""
	default:
		return false
	}
}
