package ocppmanager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 24

	chargerPath       = "/api/charger"
	connectorPath     = "/api/connector"
	tagPath           = "/api/rfid-tag"
	authorizationPath = "/api/charge-authorization"
)

// charger is a station of OCPP Manager.
type charger struct {
	Name string `json:"friendlyName"`
	// Code is the station id in lower case.
	Code string `json:"shortcode"`
	ID   int    `json:"id"`
}

// newCharger is a station to add.
type newCharger struct {
	Name string `json:"friendlyName"`
	Code string `json:"shortcode"`
}

// changedCharger is a station with another status.
type changedCharger struct {
	Name   string `json:"friendlyName"`
	Code   string `json:"shortcode"`
	Status string `json:"status"`
}

// connector is a connector that a station has reported.
type connector struct {
	ID     int `json:"id"`
	Number int `json:"connectorId"`
}

// rfidTag is an id token.
type rfidTag struct {
	Tag string `json:"rfidTag"`
	ID  int    `json:"id"`
}

// newTag is an id token to add.
type newTag struct {
	Name string `json:"friendlyName"`
	Tag  string `json:"rfidTag"`
}

// authorization lets an id token charge at one charger.
type authorization struct {
	ID        int `json:"id"`
	ChargerID int `json:"chargerId"`
	TagID     int `json:"rfidTagId"`
}

// newAuthorization is an authorization to add.
type newAuthorization struct {
	ExpiryDate *string `json:"expiryDate"`
	ChargerID  int     `json:"chargerId"`
	TagID      int     `json:"rfidTagId"`
}

// reset is the body of the request for Reset. UnlockConnector ignores it.
type reset struct {
	Type string `json:"type"`
}

// shortcode returns the station id as OCPP Manager keeps it.
func shortcode(stationID string) string {
	return strings.ToLower(stationID)
}

// charger returns the charger of a station.
func (t *Target) charger(
	ctx context.Context,
	stationID string,
) (charger, error) {
	var chargers []charger

	err := t.send(ctx, http.MethodGet, chargerPath, nil, &chargers)
	if err != nil {
		return charger{}, fmt.Errorf("list the chargers: %w", err)
	}

	for _, one := range chargers {
		if one.Code == shortcode(stationID) {
			return one, nil
		}
	}

	return charger{}, fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
}

// setStatus gives the charger another status.
func (t *Target) setStatus(
	ctx context.Context,
	changed charger,
	status string,
) error {
	path := fmt.Sprintf("%s/%d", chargerPath, changed.ID)

	err := t.send(ctx, http.MethodPatch, path, changedCharger{
		Name: changed.Name, Code: changed.Code, Status: status,
	}, nil)
	if err != nil {
		return fmt.Errorf("set the status of the charger: %w", err)
	}

	return nil
}

// tag returns the id token, and adds it when OCPP Manager does not have it.
func (t *Target) tag(ctx context.Context, idToken string) (rfidTag, error) {
	var tags []rfidTag

	err := t.send(ctx, http.MethodGet, tagPath, nil, &tags)
	if err != nil {
		return rfidTag{}, fmt.Errorf("list the id tokens: %w", err)
	}

	for _, one := range tags {
		if one.Tag == idToken {
			return one, nil
		}
	}

	var added rfidTag

	err = t.send(ctx, http.MethodPost, tagPath,
		newTag{Name: idToken, Tag: idToken}, &added)
	if err != nil {
		return rfidTag{}, fmt.Errorf("add the id token: %w", err)
	}

	return added, nil
}

// dropAuthorizations deletes the authorizations for which drop is true.
func (t *Target) dropAuthorizations(
	ctx context.Context,
	drop func(one authorization) bool,
) error {
	var authorizations []authorization

	err := t.send(ctx, http.MethodGet, authorizationPath, nil, &authorizations)
	if err != nil {
		return fmt.Errorf("list the authorizations: %w", err)
	}

	for _, one := range authorizations {
		if !drop(one) {
			continue
		}

		path := fmt.Sprintf("%s/%d", authorizationPath, one.ID)

		err = t.send(ctx, http.MethodDelete, path, nil, nil)
		if err != nil {
			return fmt.Errorf("delete an authorization: %w", err)
		}
	}

	return nil
}

// unlockPath returns the path for UnlockConnector. OCPP Manager has a connector
// after the station has sent a StatusNotification for it.
func (t *Target) unlockPath(
	ctx context.Context,
	owner charger,
	number int,
) (string, error) {
	var connectors []connector

	path := fmt.Sprintf("%s/charger/%d", connectorPath, owner.ID)

	err := t.send(ctx, http.MethodGet, path, nil, &connectors)
	if err != nil {
		return "", fmt.Errorf("list the connectors: %w", err)
	}

	for _, one := range connectors {
		if one.Number == number {
			return fmt.Sprintf("%s/%d/unlock-connector",
				connectorPath, one.ID), nil
		}
	}

	return "", fmt.Errorf("%w: OCPP Manager unlocks only a connector that the "+
		"station has reported, and not %d", control.ErrNotSupported, number)
}

// addCharger returns the charger of the station with the status Accepted. A
// station that has connected before it is registered is there as Pending.
func (t *Target) addCharger(
	ctx context.Context,
	stationID string,
) (charger, error) {
	found, err := t.charger(ctx, stationID)
	if err == nil {
		return found, t.setStatus(ctx, found, accepted)
	}

	if !errors.Is(err, control.ErrUnknownStation) {
		return found, err
	}

	err = t.send(ctx, http.MethodPost, chargerPath,
		newCharger{Name: stationID, Code: shortcode(stationID)}, &found)

	return found, err
}

// grant authorizes the id token for each charger.
func (t *Target) grant(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	var expiry *string

	if token.ExpiryDate != nil {
		text := token.ExpiryDate.String()
		expiry = &text
	}

	var chargers []charger

	err := t.send(ctx, http.MethodGet, chargerPath, nil, &chargers)
	if err != nil {
		return fmt.Errorf("list the chargers: %w", err)
	}

	err = t.authorize(ctx, idToken, chargers, expiry)
	if err != nil {
		return err
	}

	t.granted[idToken] = expiry

	return nil
}

// revoke takes all authorizations of the id token away.
func (t *Target) revoke(ctx context.Context, idToken string) error {
	delete(t.granted, idToken)

	tag, err := t.tag(ctx, idToken)
	if err != nil {
		return err
	}

	return t.dropAuthorizations(ctx, func(one authorization) bool {
		return one.TagID == tag.ID
	})
}

// authorize gives the id token one authorization for each of the chargers.
func (t *Target) authorize(
	ctx context.Context,
	idToken string,
	chargers []charger,
	expiry *string,
) error {
	tag, err := t.tag(ctx, idToken)
	if err != nil {
		return err
	}

	err = t.dropAuthorizations(ctx, func(one authorization) bool {
		return one.TagID == tag.ID &&
			slices.ContainsFunc(chargers, func(owner charger) bool {
				return owner.ID == one.ChargerID
			})
	})
	if err != nil {
		return err
	}

	for _, owner := range chargers {
		err = t.send(ctx, http.MethodPost, authorizationPath, newAuthorization{
			ChargerID: owner.ID, TagID: tag.ID, ExpiryDate: expiry,
		}, nil)
		if err != nil {
			return fmt.Errorf("authorize the id token: %w", err)
		}
	}

	return nil
}

// send calls the API, and reads the data of the answer into result.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body, result any,
) error {
	text, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+path, bytes.NewReader(text))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return read(resp.StatusCode, answer, result)
}

// read reads the data of an answer into result, unless result is nil.
func read(status int, answer []byte, result any) error {
	if status != http.StatusOK && status != http.StatusCreated {
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, status, answer)
	}

	if result == nil {
		return nil
	}

	err := json.Unmarshal(answer, &struct {
		Data any `json:"data"`
	}{Data: result})
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}
