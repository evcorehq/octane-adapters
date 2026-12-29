package savekar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"

	"github.com/evcorehq/octaneadapters/control"
)

// maxAnswerBytes bounds how much of an answer the adapter reads. The list of
// stations has every charger in it.
const maxAnswerBytes = 1 << 26

// noNumber stands for the number of something that the CSMS does not have.
const noNumber = 0

// operator is an operator with a token of the CSMS.
type operator struct {
	target *Target
	token  string
	userID int
}

// ownerID names the account that owns a site, a charger or an RFID user.
const ownerID = "owner_id"

// session is the answer to a login.
type session struct {
	Token string `json:"token"`
	User  item   `json:"user"`
}

// login returns the operator with a new token. A token ends after a day, and
// a call for each step is cheap, so the adapter keeps none.
func (t *Target) login(ctx context.Context) (*operator, error) {
	var answer struct {
		Data session `json:"data"`
	}

	visitor := &operator{target: t, token: "", userID: noNumber}

	err := visitor.send(ctx, http.MethodPost, loginPath, map[string]string{
		"email": t.cfg.Email, "password": t.cfg.Password,
	}, &answer)
	if err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}

	return &operator{
		target: t, token: answer.Data.Token, userID: answer.Data.User.ID,
	}, nil
}

// item is a site, a charger, an RFID user or an account in an answer.
//
//nolint:tagliatelle // the names of the API
type item struct {
	Name      string `json:"name"`
	SiteName  string `json:"station_name"`
	Tag       string `json:"rfid_tag"`
	ID        int    `json:"id"`
	ChargerID int    `json:"charger_id"`
	TagID     int    `json:"rfid_user_id"`
}

// find returns the first item of a list for which match is true, or nil.
func (o *operator) find(
	ctx context.Context,
	path string,
	match func(item) bool,
) (*item, error) {
	var list struct {
		Data []item `json:"data"`
	}

	err := o.send(ctx, http.MethodGet, path, nil, &list)
	if err != nil {
		return nil, fmt.Errorf("read a list: %w", err)
	}

	index := slices.IndexFunc(list.Data, match)
	if index < noNumber {
		return nil, nil //nolint:nilnil // no item is no error
	}

	return &list.Data[index], nil
}

// charger returns the number that the CSMS gave the station.
func (o *operator) charger(
	ctx context.Context,
	stationID string,
) (int, error) {
	one, err := o.find(ctx, chargersPath+everything,
		func(one item) bool { return one.Name == stationID })
	if err != nil {
		return noNumber, err
	}

	if one == nil {
		return noNumber, fmt.Errorf(
			"%w: %q",
			control.ErrUnknownStation,
			stationID,
		)
	}

	return one.ChargerID, nil
}

// tag returns the RFID user with the id token, or nil.
func (o *operator) tag(ctx context.Context, idToken string) (*item, error) {
	return o.find(ctx,
		tagsPath+everything+"&search="+url.QueryEscape(idToken),
		func(one item) bool { return one.Tag == idToken })
}

// site returns the number of the site for Octane, and creates it when the CSMS
// has none.
func (o *operator) site(ctx context.Context) (int, error) {
	one, err := o.find(ctx, sitesPath+everything,
		func(one item) bool { return one.SiteName == octane })
	if err != nil {
		return noNumber, err
	}

	if one != nil {
		return one.ID, nil
	}

	var created struct {
		Data item `json:"data"`
	}

	err = o.send(ctx, http.MethodPost, sitesPath, map[string]any{
		"station_name":            octane,
		"street_name":             unknown,
		"state":                   unknown,
		"city":                    unknown,
		"postal_code":             unknown,
		"latitude":                nothing,
		"longitude":               nothing,
		"on_site_person_name":     unknown,
		"on_site_contact_details": unknown,
		"emergency_contact":       unknown,
		ownerID:                   o.userID,
	}, &created)
	if err != nil {
		return noNumber, fmt.Errorf("create a site: %w", err)
	}

	return created.Data.ID, nil
}

// send sends body as JSON, and reads the answer into result. Both may be nil.
func (o *operator) send(
	ctx context.Context,
	method, path string,
	body, result any,
) error {
	content, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	if body == nil {
		content = nil
	}

	req, err := http.NewRequestWithContext(
		ctx, method, o.target.cfg.URL+path, bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.token)

	answer, err := o.target.do(req)
	if err != nil || result == nil {
		return err
	}

	err = json.Unmarshal(answer, result)
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}

// do sends the request, and returns the answer when it is a success.
func (t *Target) do(req *http.Request) ([]byte, error) {
	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	if resp.StatusCode != http.StatusOK &&
		resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, resp.StatusCode, answer)
	}

	return answer, nil
}
