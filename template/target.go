package template

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// commandWait is how long SendCommand waits for an early refusal.
	// Octane gives a control call 10 seconds.
	commandWait = 2 * time.Second
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 16
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("template: invalid configuration")

// Config is the configuration of a [Target].
//
// Adapt: add what your CSMS needs, such as a tenant or a user name.
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// APIURL is the address of the API of the CSMS. Required.
	APIURL string
	// APIKey is sent as a bearer token with each request.
	APIKey string
}

// Target does the operator steps of Octane through the API of the CSMS.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	cfg Config
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.APIURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: APIURL %q is not an absolute URL",
			ErrConfig, cfg.APIURL)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.APIURL = strings.TrimSuffix(cfg.APIURL, "/")

	return &Target{Unsupported: control.Unsupported{}, cfg: cfg}, nil
}

// RegisterStation makes the station known to the CSMS.
//
// Adapt: send each field that your CSMS can store, and refuse each other one.
// Never ignore a field: the story would then test something else than it says.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil {
		return fmt.Errorf("%w: the CSMS has no API for security profiles",
			control.ErrNotSupported)
	}

	if station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: the CSMS stores nothing about the client "+
			"certificate of a station", control.ErrNotSupported)
	}

	return t.send(ctx, http.MethodPut,
		"/stations/"+url.PathEscape(stationID),
		map[string]string{"ocppVersion": station.OCPPVersion})
}

// ProvisionIDToken stores the id token.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	if token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: the CSMS has no groups and no accounts",
			control.ErrNotSupported)
	}

	body := map[string]string{
		"ocppVersion": token.OCPPVersion,
		"status":      token.Status, "type": token.Type,
	}
	if token.ExpiryDate != nil {
		body["expiryDate"] = token.ExpiryDate.String()
	}

	return t.send(ctx, http.MethodPut,
		"/tokens/"+url.PathEscape(idToken), body)
}

// SendCommand asks the CSMS to send the action to the station.
//
// Adapt: call t.send directly when your CSMS answers before the station has
// answered.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	path := "/stations/" + url.PathEscape(stationID) + "/commands/" + action

	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.send(ctx, http.MethodPost, path, payload)
		},
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// send sends body as JSON, and turns the answer of the CSMS into an error of
// package control.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body any,
) error {
	content, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.APIURL+path, bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.cfg.APIKey)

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

	return statusError(resp.StatusCode, method+" "+path, answer)
}

// statusError returns the error for an answer of the CSMS, or nil.
//
// Adapt: tell the answers of your CSMS apart. The text of the answer goes to
// the log of the story, so a person can see why a step failed.
func statusError(status int, request string, answer []byte) error {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusNotFound:
		return fmt.Errorf("%w: %s: %s",
			control.ErrUnknownStation, request, answer)
	default:
		return fmt.Errorf("%w: %s: HTTP %d: %s",
			control.ErrCSMSRefused, request, status, answer)
	}
}
