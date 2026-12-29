package evserverlite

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
	// csrfValue is the value of the CSRF cookie and of its header. The server
	// only checks that both are the same.
	csrfValue = "octane"
)

// errSignIn means that the server does not take the access token.
var errSignIn = fmt.Errorf("%w: not signed in", control.ErrCSMSRefused)

// errNotFound means that the server does not have the object of the path.
var errNotFound = fmt.Errorf("%w: not found", control.ErrCSMSRefused)

// errConflict means that the object exists, or that it is in use.
var errConflict = fmt.Errorf("%w: conflict", control.ErrCSMSRefused)

// credentials are the body of the sign-in.
type credentials struct {
	Tenant   string `json:"tenant"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// send calls the API with the access token, and signs in when the server asks
// for it. When answer is not nil, it gets the JSON of the answer.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body, answer any,
) error {
	token, err := t.accessToken(ctx, "")
	if err != nil {
		return err
	}

	err = t.call(ctx, token, method, path, body, answer)
	if !errors.Is(err, errSignIn) {
		return err
	}

	token, err = t.accessToken(ctx, token)
	if err != nil {
		return err
	}

	return t.call(ctx, token, method, path, body, answer)
}

// accessToken returns the access token. It signs in when there is none, or when
// the server has refused the one that there is.
func (t *Target) accessToken(
	ctx context.Context,
	refused string,
) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.token != refused {
		return t.token, nil
	}

	var session struct {
		Token string `json:"token"`
	}

	err := t.call(ctx, "", http.MethodPost, "/auth/app/signin", credentials{
		Tenant: t.cfg.Tenant, Email: t.cfg.Email, Password: t.cfg.Password,
	}, &session)
	if err != nil {
		return "", fmt.Errorf("sign in: %w", err)
	}

	t.token = session.Token

	return t.token, nil
}

// call sends one request, and turns the answer into an error of package
// control.
func (t *Target) call(
	ctx context.Context,
	token, method, path string,
	body, answer any,
) error {
	content, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.URL+apiPath+path, bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	setHeader(req.Header, token)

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

	err = statusError(resp.StatusCode, text)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}

	if answer == nil {
		return nil
	}

	err = json.Unmarshal(text, answer)
	if err != nil {
		return fmt.Errorf("%w: %s %s: read the answer: %w",
			control.ErrCSMSRefused, method, path, err)
	}

	return nil
}

// setHeader sets the header of a request. The language is the one of the error
// texts.
func setHeader(header http.Header, token string) {
	header.Set("Content-Type", "application/json")
	header.Set("Accept-Language", "en")
	header.Set("Cookie", "XSRF-TOKEN="+csrfValue)
	header.Set("X-Xsrf-Token", csrfValue)

	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
}

// statusError returns the error for an answer of the server, or nil.
func statusError(status int, answer []byte) error {
	reason := control.ErrCSMSRefused

	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		reason = errSignIn
	case http.StatusNotFound:
		reason = errNotFound
	case http.StatusConflict:
		reason = errConflict
	default:
	}

	return fmt.Errorf("%w: HTTP %d: %s", reason, status, answer)
}
