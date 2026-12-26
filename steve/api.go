package steve

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/octane-adapters/control"
)

// maxAnswerBytes bounds how much of an answer the adapter reads.
const maxAnswerBytes = 1 << 22

// apiError is an answer of the REST API that is no success.
type apiError struct {
	request string
	body    string
	status  int
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s: HTTP %d: %s", e.request, e.status, e.body)
}

// Unwrap gives the error of package control for the answer.
func (*apiError) Unwrap() error { return control.ErrCSMSRefused }

// call sends a request to the REST API, and decodes the answer into result,
// unless result is nil.
func (t *Target) call(
	ctx context.Context,
	method, path string,
	body, result any,
) error {
	content, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+path, bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(t.cfg.User, t.cfg.APIPassword)

	got, err := send(t.cfg.HTTPClient, req)
	if err != nil {
		return err
	}

	if got.status >= http.StatusMultipleChoices {
		return &apiError{
			request: method + " " + path, status: got.status, body: got.body,
		}
	}

	if result == nil {
		return nil
	}

	err = json.Unmarshal([]byte(got.body), result)
	if err != nil {
		return fmt.Errorf("%w: %s %s: decode the answer: %w",
			control.ErrCSMSRefused, method, path, err)
	}

	return nil
}

// answer is an answer of SteVe.
type answer struct {
	body     string
	location string
	status   int
}

// send sends the request, and reads the whole answer.
func send(client *http.Client, req *http.Request) (answer, error) {
	resp, err := client.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return answer{}, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return answer{
		body: string(body), location: resp.Header.Get("Location"),
		status: resp.StatusCode,
	}, nil
}
