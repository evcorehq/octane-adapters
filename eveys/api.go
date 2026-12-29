package eveys

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// maxBodyBytes bounds how much of a body the adapter reads.
const maxBodyBytes = 1 << 20

// errNotFound is the answer 404 of the gateway: it does not know the station,
// or the station is not connected.
var errNotFound = fmt.Errorf("%w: the station is not known or not connected",
	control.ErrCSMSRefused)

// errNoAnswer is the answer 504 of the gateway: the station did not answer in
// time.
var errNoAnswer = fmt.Errorf("%w: the station did not answer",
	control.ErrCSMSRefused)

// send does one request with the REST API of the gateway.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body any,
) error {
	_, err := t.ask(ctx, method, path, body)

	return err
}

// ask does one request with the REST API of the gateway. It returns the status
// of the answer, which is the one of the station for a command.
func (t *Target) ask(
	ctx context.Context,
	method, path string,
	body any,
) (string, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+path, bytes.NewReader(encoded))
	if err != nil {
		return "", fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.cfg.Token)

	resp, err := csms.Exchange(t.cfg.HTTPClient, req)
	if err != nil {
		return "", err
	}

	var done struct {
		Status string `json:"status"`
	}

	// Not each answer has a status.
	_ = json.Unmarshal(resp.Body, &done)

	return done.Status, result(resp.Status, resp.Body)
}

// result turns the answer of the gateway into an error of package control.
func result(status int, answer []byte) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusGatewayTimeout:
		return errNoAnswer
	case http.StatusNotFound:
		return errNotFound
	default:
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, status, answer)
	}
}
