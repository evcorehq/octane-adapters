package evtivity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 22
	// pageSize is the largest page of a list.
	pageSize = "100"
)

// The error codes of EVtivity that the adapter tells apart.
const (
	codeStationNotFound = "STATION_NOT_FOUND"
	codeStationExists   = "STATION_ID_EXISTS"
	codeTokenNotFound   = "TOKEN_NOT_FOUND"
	codeNotPending      = "NOT_PENDING"
	codeNotBlocked      = "NOT_BLOCKED"
	codeEVSEExists      = "DUPLICATE_EVSE_ID"
	codeWrongVersion    = "OCPP_VERSION_MISMATCH"
	codeDowngrade       = "SECURITY_PROFILE_DOWNGRADE"
	//nolint:gosec // an error code
	codeCredentials = "STATION_CREDENTIALS_ROUTE_REQUIRED"
)

// apiError is an answer of EVtivity that is no success.
type apiError struct {
	request string
	code    string
	body    string
	status  int
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s: HTTP %d: %s", e.request, e.status, e.body)
}

// Unwrap gives the error of package control for the answer.
func (e *apiError) Unwrap() error {
	switch e.code {
	case codeStationNotFound:
		return control.ErrUnknownStation
	case codeWrongVersion, codeCredentials:
		return control.ErrNotSupported
	default:
		return control.ErrCSMSRefused
	}
}

// hasCode reports whether err is an answer with one of the error codes.
func hasCode(err error, codes ...string) bool {
	var answer *apiError

	return errors.As(err, &answer) && slices.Contains(codes, answer.code)
}

// unless returns err, or nil when it is an answer with one of the codes.
func unless(err error, codes ...string) error {
	if hasCode(err, codes...) {
		return nil
	}

	return err
}

// call sends a request with the access token, and signs in again when EVtivity
// does not take the token any more. It decodes the answer into result, unless
// result is nil.
func (t *Target) call(
	ctx context.Context,
	method, path string,
	body, result any,
) (int, error) {
	token, err := t.accessToken(ctx, "")
	if err != nil {
		return noStatus, err
	}

	status, err := t.send(ctx, method, path, token, body, result)
	if status != http.StatusUnauthorized {
		return status, err
	}

	token, err = t.accessToken(ctx, token)
	if err != nil {
		return noStatus, err
	}

	return t.send(ctx, method, path, token, body, result)
}

// noStatus is the status of a request without an answer.
const noStatus = 0

// accessToken returns the cached access token, or signs in when there is none
// or when it is still the refused one.
func (t *Target) accessToken(
	ctx context.Context,
	refused string,
) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.token != refused {
		return t.token, nil
	}

	var answer struct {
		Token string `json:"token"`
	}

	_, err := t.send(ctx, http.MethodPost, "/v1/auth/login", "",
		map[string]string{
			"email": t.cfg.Email, "password": t.cfg.Password,
		}, &answer)
	if err != nil {
		return "", fmt.Errorf("sign in to EVtivity: %w", err)
	}

	if answer.Token == "" {
		return "", fmt.Errorf("%w: the sign-in gave no access token",
			control.ErrCSMSRefused)
	}

	t.token = answer.Token

	return t.token, nil
}

// send sends one request. It returns the status of the answer, and an
// [apiError] when it is no success.
func (t *Target) send(
	ctx context.Context,
	method, path, token string,
	body, result any,
) (int, error) {
	req, err := newRequest(ctx, method, t.cfg.APIURL+path, body)
	if err != nil {
		return noStatus, err
	}

	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return noStatus, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return noStatus, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	if resp.StatusCode >= http.StatusMultipleChoices {
		return resp.StatusCode, newAPIError(
			method+" "+path, resp.StatusCode, answer)
	}

	if result == nil {
		return resp.StatusCode, nil
	}

	err = json.Unmarshal(answer, result)
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%w: %s %s: decode the answer: %w",
			control.ErrCSMSRefused, method, path, err)
	}

	return resp.StatusCode, nil
}

// newRequest makes a request. EVtivity refuses an empty body that is said to
// be JSON, so a request without a body has no content type.
func newRequest(
	ctx context.Context,
	method, target string,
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
		ctx, method, target, bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func newAPIError(request string, status int, answer []byte) error {
	var body struct {
		Code string `json:"code"`
	}

	// An answer that is not JSON has no code.
	_ = json.Unmarshal(answer, &body)

	return &apiError{
		request: request, code: body.Code, body: string(answer),
		status: status,
	}
}

// firstPage is the number of the first page of a list.
const firstPage = 1

// find returns the rows of a list that match. EVtivity searches for a part of
// a text, in several fields, so the caller compares the whole one.
func find[Row any](
	ctx context.Context,
	target *Target,
	list, text string,
	matches func(Row) bool,
) ([]Row, error) {
	query := url.Values{"search": {text}, "limit": {pageSize}}

	var rows []Row

	// EVtivity gives a list in pages.
	for page := firstPage; ; page++ {
		query.Set("page", strconv.Itoa(page))

		var answer struct {
			Data  []Row `json:"data"`
			Total int   `json:"total"`
		}

		_, err := target.call(
			ctx, http.MethodGet, list+"?"+query.Encode(), nil, &answer)
		if err != nil {
			return nil, err
		}

		rows = append(rows, answer.Data...)
		if len(answer.Data) == notSet || len(rows) >= answer.Total {
			break
		}
	}

	rows = slices.DeleteFunc(rows, func(row Row) bool { return !matches(row) })
	if len(rows) == notSet {
		return nil, nil
	}

	return rows, nil
}
