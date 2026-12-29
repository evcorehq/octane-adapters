package homeassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 24
	// pollInterval is the time between two looks at the states.
	pollInterval = 250 * time.Millisecond
	statesPath   = "/api/states"
)

var (
	// errNoEntity means that Home Assistant has no such entity.
	errNoEntity = fmt.Errorf("%w: Home Assistant has no such entity",
		control.ErrCSMSRefused)
	// errNotYet means that a later look can give another result.
	errNotYet = fmt.Errorf("%w: Home Assistant does not show it yet",
		control.ErrCSMSRefused)
)

// entityState is the state of an entity of Home Assistant.
type entityState struct {
	ID    string `json:"entity_id"` //nolint:tagliatelle // of Home Assistant
	State string `json:"state"`
}

// entity returns the state of an entity, or errNoEntity.
func (t *Target) entity(ctx context.Context, id string) (string, error) {
	var state entityState

	err := t.send(ctx, http.MethodGet, statesPath+"/"+url.PathEscape(id),
		nil, &state)

	return state.State, err
}

// states returns the states of all entities.
func (t *Target) states(ctx context.Context) ([]entityState, error) {
	var states []entityState

	err := t.send(ctx, http.MethodGet, statesPath, nil, &states)

	return states, err
}

// post runs a service of Home Assistant.
func (t *Target) post(ctx context.Context, wanted service) error {
	body, err := json.Marshal(wanted.data)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	path := "/api/services/" + wanted.name
	if wanted.answers {
		path += "?return_response"
	}

	return t.send(ctx, http.MethodPost, path, body, new(any))
}

// waitFor calls look until it returns another error than errNotYet, or until
// the time is over. The time also ends a request of look.
func (t *Target) waitFor(
	ctx context.Context,
	look func(ctx context.Context) error,
) error {
	ctx, cancel := context.WithTimeout(ctx, t.cfg.StateWait)
	defer cancel()

	for {
		err := look(ctx)
		if !errors.Is(err, errNotYet) {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(pollInterval):
		}
	}
}

// send calls the API, and reads the answer into result.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body []byte,
	result any,
) error {
	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+t.cfg.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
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

// read reads an answer into result.
func read(status int, answer []byte, result any) error {
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return errNoEntity
	default:
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, status, answer)
	}

	err := json.Unmarshal(answer, result)
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}
