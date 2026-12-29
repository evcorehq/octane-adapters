package dallmann

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

// The authorization statuses that OCPP.Core can answer for a stored tag, and
// Invalid for one that it does not have.
const (
	statusAccepted = "Accepted"
	statusBlocked  = "Blocked"
	statusExpired  = "Expired"
	statusInvalid  = "Invalid"
)

const day = 24 * time.Hour

// tagForm is the form of a tag.
func tagForm() form {
	return form{path: "/Home/ChargeTag/", idField: "TagId"}
}

// ProvisionIDToken stores the id token as a tag, or deletes the tag for the
// status Invalid.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	fields, err := tagFields(idToken, token, time.Now())
	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if token.Status == statusInvalid {
		err = t.remove(ctx, tagForm(), idToken, fields)
	} else {
		err = t.store(ctx, tagForm(), idToken, fields)
	}

	if err != nil {
		return fmt.Errorf("store the tag: %w", err)
	}

	return nil
}

// tagFields are the fields of the form of a tag.
func tagFields(
	idToken string,
	token control.IDToken,
	now time.Time,
) (url.Values, error) {
	switch {
	case token.Account != nil:
		return nil, fmt.Errorf("%w: OCPP.Core has no accounts",
			control.ErrNotSupported)
	case strings.Contains(idToken, slash):
		return nil, fmt.Errorf("%w: OCPP.Core takes no tag with a slash",
			control.ErrNotSupported)
	default:
	}

	switch token.Status {
	case statusAccepted, statusBlocked, statusExpired, statusInvalid:
	default:
		return nil, fmt.Errorf("%w: OCPP.Core cannot store the status %s",
			control.ErrNotSupported, token.Status)
	}

	lastDay, err := lastDay(token, now)
	if err != nil {
		return nil, err
	}

	return url.Values{
		"TagName": {idToken}, "ParentTagId": {token.GroupID},
		"ExpiryDate": {lastDay},
		"Blocked":    {strconv.FormatBool(token.Status == statusBlocked)},
	}, nil
}

// lastDay is the last day on which the tag is valid, or an empty text for a tag
// that does not expire.
func lastDay(token control.IDToken, now time.Time) (string, error) {
	end := now.UTC().Truncate(day)

	switch {
	case token.ExpiryDate != nil:
		end = token.ExpiryDate.Value().UTC()
	case token.Status != statusExpired:
		return "", nil
	default:
	}

	if !end.Equal(end.Truncate(day)) {
		return "", fmt.Errorf("%w: OCPP.Core stores the day on which a tag "+
			"expires, without a time", control.ErrNotSupported)
	}

	past := !end.After(now)
	if (token.Status == statusExpired && !past) ||
		(token.Status == statusAccepted && past) {
		return "", fmt.Errorf("%w: OCPP.Core takes the status %s from the "+
			"expiry date", control.ErrNotSupported, token.Status)
	}

	return end.Add(-day).Format(time.DateOnly), nil
}
