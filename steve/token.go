package steve

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const tagsPath = "/api/v1/ocppTags"

// The authorization statuses that SteVe can give a tag, and Invalid for a tag
// that it does not have.
const (
	statusAccepted = "Accepted"
	statusBlocked  = "Blocked"
	statusExpired  = "Expired"
	statusInvalid  = "Invalid"
)

// tag is a tag of the REST API.
type tag struct {
	ParentIDTag *string `json:"parentIdTag"`
	ExpiryDate  *string `json:"expiryDate"`
	IDTag       string  `json:"idTag"`
	// MaxTransactions is how many transactions may run at the same time.
	MaxTransactions int `json:"maxActiveTransactionCount"`
	Key             int `json:"ocppTagPk,omitempty"`
}

const (
	// noTransaction makes SteVe answer Blocked.
	noTransaction = 0
	// eachTransaction is no limit. A story can leave a transaction open.
	eachTransaction = -1
	// noKey is the key of a tag that SteVe does not have yet.
	noKey = 0
)

// matches reports whether SteVe sends info for the tag.
func (row tag) matches(info tagInfo, now time.Time) bool {
	expires, err := row.expires()

	parent := ""
	if row.ParentIDTag != nil {
		parent = *row.ParentIDTag
	}

	return err == nil && row.Key != noKey &&
		info.Status == row.status(expires, now) &&
		strings.EqualFold(info.ParentIDTag, parent) &&
		info.ExpiryDate.Equal(expires)
}

// expires returns the expiry date of the tag, or the zero time without one.
func (row tag) expires() (time.Time, error) {
	if row.ExpiryDate == nil {
		return time.Time{}, nil
	}

	date, err := time.Parse(time.RFC3339, *row.ExpiryDate)
	if err != nil {
		return date, fmt.Errorf("read the expiry date: %w", err)
	}

	return date, nil
}

// status returns the status that SteVe calculates for the tag at the time now.
func (row tag) status(expires, now time.Time) string {
	switch {
	case row.MaxTransactions == noTransaction:
		return statusBlocked
	case !expires.IsZero() && expires.Before(now):
		return statusExpired
	default:
		return statusAccepted
	}
}

func (row tag) path() string { return tagsPath + "/" + strconv.Itoa(row.Key) }

// tagCharacters matches an id token that SteVe takes.
var tagCharacters = regexp.MustCompile(`^[a-zA-Z0-9.:_#-]+$`)

// ProvisionIDToken stores the id token as a tag.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	err := checkToken(idToken, token)
	if err != nil {
		return err
	}

	stored, err := t.findTag(ctx, idToken)
	if err != nil {
		return err
	}

	if token.Status == statusInvalid {
		return t.deleteTag(ctx, stored)
	}

	want := newTag(idToken, token)
	want.Key = stored.Key

	want, err = t.storeTag(ctx, want)
	if err != nil || token.Status != statusExpired {
		return err
	}

	err = t.call(ctx, http.MethodPatch, want.path()+"/expire", nil, nil)
	if err != nil {
		return fmt.Errorf("expire the tag: %w", err)
	}

	return nil
}

// deleteTag deletes the tag, when SteVe has it.
func (t *Target) deleteTag(ctx context.Context, row tag) error {
	if row.Key == noKey {
		return nil
	}

	err := t.call(ctx, http.MethodDelete, row.path(), nil, nil)
	if err != nil {
		return fmt.Errorf("delete the tag: %w", err)
	}

	return nil
}

// checkToken returns an error for a token that SteVe cannot store.
func checkToken(idToken string, token control.IDToken) error {
	switch {
	case token.Type != "" || token.Account != nil:
		return fmt.Errorf("%w: SteVe has no id tokens of OCPP 2.x",
			control.ErrNotSupported)
	case !tagCharacters.MatchString(idToken):
		return fmt.Errorf("%w: SteVe takes only letters, digits and .:_#- in "+
			"an id token", control.ErrNotSupported)
	case token.Status == statusExpired && token.ExpiryDate != nil:
		return fmt.Errorf("%w: SteVe sets the date of an Expired id token "+
			"itself", control.ErrNotSupported)
	default:
		return nil
	}
}

func acceptedTag(idToken string) tag {
	return tag{
		IDTag: idToken, MaxTransactions: eachTransaction, Key: noKey,
		ParentIDTag: nil, ExpiryDate: nil,
	}
}

func newTag(idToken string, token control.IDToken) tag {
	row := acceptedTag(idToken)

	if token.Status == statusBlocked {
		row.MaxTransactions = noTransaction
	}

	if token.GroupID != "" {
		row.ParentIDTag = &token.GroupID
	}

	if token.ExpiryDate != nil {
		date := token.ExpiryDate.String()
		row.ExpiryDate = &date
	}

	return row
}

// storeTag creates the tag, or updates the one with the same key. It returns
// the tag as SteVe has it.
func (t *Target) storeTag(ctx context.Context, row tag) (tag, error) {
	if row.ParentIDTag != nil {
		err := t.ensureTag(ctx, *row.ParentIDTag)
		if err != nil {
			return row, err
		}
	}

	method, path := http.MethodPost, tagsPath
	if row.Key != noKey {
		method, path = http.MethodPut, row.path()
	}

	err := t.call(ctx, method, path, row, &row)
	if err != nil {
		return row, fmt.Errorf("store the tag: %w", err)
	}

	return row, nil
}

// ensureTag makes the parent tag when it is absent.
func (t *Target) ensureTag(ctx context.Context, idToken string) error {
	stored, err := t.findTag(ctx, idToken)
	if stored.Key != noKey || err != nil {
		return err
	}

	err = t.call(
		ctx, http.MethodPost, tagsPath, acceptedTag(idToken), nil)
	if err != nil {
		return fmt.Errorf("create the parent tag: %w", err)
	}

	return nil
}

// findTag returns the tag with the text, or one with the key [noKey]. SteVe
// takes upper and lower case letters as the same, and so does OCPP 1.6
// (section 7.28, IdToken).
func (t *Target) findTag(ctx context.Context, idToken string) (tag, error) {
	var rows []tag

	query := url.Values{"idTag": {idToken}}

	err := t.call(ctx, http.MethodGet, tagsPath+"?"+query.Encode(), nil, &rows)
	if err != nil {
		return acceptedTag(idToken), fmt.Errorf("find the tag: %w", err)
	}

	for _, row := range rows {
		return row, nil
	}

	return acceptedTag(idToken), nil
}
