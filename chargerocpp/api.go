package chargerocpp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/evcorehq/octaneadapters/control"
)

// notBlocked is the value of [card.Blocked] of a card that is not blocked.
const notBlocked = 0

// card is an RFID card of the CSMS.
type card struct {
	IDTag   string `json:"id_tag"` //nolint:tagliatelle // API name
	ID      int    `json:"id"`
	Blocked int    `json:"blocked"`
}

// upload is the body that adds cards.
type upload struct {
	Cards []newCard `json:"rfids"`
}

// newCard is one card of an [upload].
type newCard struct {
	IDTag string `json:"id_tag"` //nolint:tagliatelle // API name
}

// block is the body that blocks a card, or ends that.
type block struct {
	Blocked bool `json:"blocked"`
}

// cardsOf returns each card with the id token, or nil.
func (t *Target) cardsOf(ctx context.Context, idToken string) ([]card, error) {
	var all []card

	err := t.send(ctx, http.MethodGet, cardsPath, nil, &all)
	if err != nil {
		return nil, fmt.Errorf("list the cards: %w", err)
	}

	var found []card

	for _, one := range all {
		if one.IDTag == idToken {
			found = append(found, one)
		}
	}

	return found, nil
}

// addCard adds a card with the id token and returns it.
func (t *Target) addCard(ctx context.Context, idToken string) ([]card, error) {
	err := t.send(ctx, http.MethodPost, uploadPath,
		upload{Cards: []newCard{{IDTag: idToken}}}, nil)
	if err != nil {
		return nil, fmt.Errorf("add a card: %w", err)
	}

	found, err := t.cardsOf(ctx, idToken)
	if err != nil {
		return nil, err
	}

	if found == nil {
		return nil, fmt.Errorf("%w: the CSMS did not store the id token %q",
			control.ErrCSMSRefused, idToken)
	}

	return found, nil
}

// setStatus gives each of the cards the status [accepted] or [blocked].
func (t *Target) setStatus(
	ctx context.Context,
	cards []card,
	status string,
) error {
	want := block{Blocked: status == blocked}

	for _, one := range cards {
		if (one.Blocked != notBlocked) == want.Blocked {
			continue
		}

		err := t.send(ctx, http.MethodPut, cardPath+strconv.Itoa(one.ID),
			want, nil)
		if err != nil {
			return fmt.Errorf("change the card: %w", err)
		}
	}

	return nil
}

// deleteCards deletes the cards.
func (t *Target) deleteCards(ctx context.Context, cards []card) error {
	for _, one := range cards {
		err := t.send(ctx, http.MethodDelete,
			cardPath+strconv.Itoa(one.ID), nil, nil)
		if err != nil {
			return fmt.Errorf("delete the card: %w", err)
		}
	}

	return nil
}

// send does one request with the API. It decodes the answer into answer, if
// that is not nil.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body, answer any,
) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	text, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	err = result(resp.StatusCode, text)
	if err != nil || answer == nil {
		return err
	}

	err = json.Unmarshal(text, answer)
	if err != nil {
		return fmt.Errorf("%w: decode the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}

// result turns the answer of the CSMS into an error of package control.
func result(status int, answer []byte) error {
	switch status {
	case http.StatusOK, http.StatusBadGateway, http.StatusGatewayTimeout:
		// With 502 and 504 the CSMS sent the command. The station answered it
		// with a CALLERROR, or not at all: the story reads that on the wire.
		return nil
	default:
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, status, answer)
	}
}
