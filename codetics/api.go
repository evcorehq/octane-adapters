package codetics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// apiPath is the part that all addresses of the API start with.
	apiPath = "/api/v1"
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 20
)

// errStationAnswer says that the CSMS sent a command, and that the station
// answered it with a CALLERROR, or not at all. The story reads that on the
// wire, so for a command it is no error.
var errStationAnswer = errors.New("the station did not accept the command")

// errInvalidRequest says that the CSMS refused a request for what is in it, and
// did nothing.
var errInvalidRequest = errors.New("the request is not valid for the CSMS")

// send sends body as JSON, or nothing when it is nil, and turns the answer of
// the CSMS into an error of package control. When answer is not nil, it gets
// the JSON of the answer.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body, answer any,
) error {
	req, err := t.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}

	text, err := t.do(req)
	if err != nil || answer == nil {
		return err
	}

	err = json.Unmarshal(text, answer)
	if err != nil {
		return fmt.Errorf("%w: %s %s: decode the answer: %w",
			control.ErrCSMSRefused, method, path, err)
	}

	return nil
}

// newRequest returns a request to the API, with its token.
func (t *Target) newRequest(
	ctx context.Context,
	method, path string,
	body any,
) (*http.Request, error) {
	var content []byte

	if body != nil {
		var err error

		content, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode the request: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.APIURL+apiPath+path, bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	if t.cfg.APIToken != "" {
		req.Header.Set("Authorization", "Bearer "+t.cfg.APIToken)
	}

	return req, nil
}

// do sends the request, and returns the text of a successful answer.
func (t *Target) do(req *http.Request) ([]byte, error) {
	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	text, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return text, statusError(
		resp.StatusCode, req.Method+" "+req.URL.Path, text)
}

// statusError returns the error for an answer of the CSMS, or nil. The text of
// the answer goes to the log of the story, so a person can see why a step
// failed.
func statusError(status int, request string, answer []byte) error {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusNotFound:
		return fmt.Errorf("%w: %s: %s",
			control.ErrUnknownStation, request, answer)
	case status == http.StatusBadGateway, status == http.StatusGatewayTimeout:
		return fmt.Errorf("%w: %w: %s: HTTP %d: %s", control.ErrCSMSRefused,
			errStationAnswer, request, status, answer)
	case status >= http.StatusBadRequest &&
		status < http.StatusInternalServerError &&
		status != http.StatusUnauthorized && status != http.StatusForbidden:
		return fmt.Errorf("%w: %w: %s: HTTP %d: %s", control.ErrCSMSRefused,
			errInvalidRequest, request, status, answer)
	default:
		return fmt.Errorf("%w: %s: HTTP %d: %s",
			control.ErrCSMSRefused, request, status, answer)
	}
}
