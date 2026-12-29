package opencpo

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
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 20
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	slash      = "/"

	chargersPath = "/api/v1/chargers"
	authPath     = "/api/v1/auth"
	tokensPath   = "/api/v1/tokens" //nolint:gosec // a path

	accepted = "Accepted"
	blocked  = "Blocked"
	expired  = "Expired"
	invalid  = "Invalid"

	// noExpiry is the last day of a token without one. OpenCPO Core cannot
	// remove a day that it has, and never sends it to a station.
	noExpiry = "9999-12-31T00:00:00Z"
	// past is the last day of an Expired token without one.
	past = "2000-01-01T00:00:00Z"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("opencpo: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// URL is the address of the REST API of OpenCPO Core. Required.
	URL string
	// APIKey is MANAGEMENT_API_KEY of OpenCPO Core. Required.
	APIKey string
}

// Target does the operator steps of Octane through the API of OpenCPO Core.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	cfg Config
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL %q is not an absolute URL",
			ErrConfig, cfg.URL)
	}

	if cfg.HTTPClient == nil || cfg.APIKey == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, slash)

	return &Target{Unsupported: control.Unsupported{}, cfg: cfg}, nil
}

// charger is a station of OpenCPO Core.
type charger struct {
	ID          string `json:"id,omitempty"`
	OCPPVersion string `json:"ocpp_version"` //nolint:tagliatelle // its API
}

// RegisterStation makes the station known, or updates its OCPP version.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	switch {
	case station.OCPPVersion == control.Version21:
		return fmt.Errorf("%w: OpenCPO Core has no OCPP 2.1",
			control.ErrNotSupported)
	case station.SecurityProfile != noSecurity,
		station.BasicAuthPassword != nil,
		station.SerialNumber != "",
		station.OrganizationName != "":
		return fmt.Errorf("%w: OpenCPO Core does not check who a station is",
			control.ErrNotSupported)
	case strings.Contains(stationID, slash):
		return fmt.Errorf("%w: OpenCPO Core takes no station id with a slash",
			control.ErrNotSupported)
	default:
	}

	err := t.send(ctx, http.MethodPost, chargersPath,
		charger{ID: stationID, OCPPVersion: station.OCPPVersion}, nil)
	if statusOf(err) == http.StatusConflict {
		err = t.send(ctx, http.MethodPut, chargerPath(stationID),
			charger{ID: "", OCPPVersion: station.OCPPVersion}, nil)
	}

	if err != nil {
		return fmt.Errorf("register the station: %w", err)
	}

	return nil
}

func chargerPath(stationID string) string {
	return chargersPath + slash + url.PathEscape(stationID)
}

// ProvisionIDToken stores the id token with its status and its last moment.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	switch {
	case token.Type != "":
		return fmt.Errorf("%w: OpenCPO Core has no API for an id token of "+
			"OCPP 2.x", control.ErrNotSupported)
	case token.GroupID != "" || token.Account != nil:
		return fmt.Errorf("%w: OpenCPO Core sends no group of an id token",
			control.ErrNotSupported)
	case token.Status == invalid:
		return t.revoke(ctx, idToken)
	default:
	}

	expiry, err := lastMoment(token)
	if err != nil {
		return err
	}

	status := token.Status
	if status == expired {
		status = accepted
	}

	err = t.send(ctx, http.MethodPost, authPath,
		map[string]string{"token": idToken, "status": status}, nil)
	if err != nil {
		return fmt.Errorf("store the id token: %w", err)
	}

	return t.setExpiry(ctx, idToken, expiry)
}

// lastMoment returns the time until which the token is valid. OpenCPO Core
// answers Expired after it, whatever the status is, and never before it.
func lastMoment(token control.IDToken) (string, error) {
	var (
		expiry string
		over   bool
	)

	if token.ExpiryDate != nil {
		expiry = token.ExpiryDate.String()
		over = token.ExpiryDate.Value().Before(time.Now())
	}

	switch {
	case token.Status == expired && expiry == "":
		return past, nil
	case token.Status == expired && over:
		return expiry, nil
	case token.Status != accepted && token.Status != blocked, over:
		return "", fmt.Errorf("%w: OpenCPO Core does not answer %s for this "+
			"id token", control.ErrNotSupported, token.Status)
	case expiry == "":
		return noExpiry, nil
	default:
		return expiry, nil
	}
}

// command is a command for one station.
type command struct {
	Action  string          `json:"action"`
	Payload json.RawMessage `json:"payload"`
}

// SendCommand asks OpenCPO Core to send the action to the station. OpenCPO Core
// answers when it has sent it.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	var station charger

	err := t.send(ctx, http.MethodGet, chargerPath(stationID), nil, &station)
	if statusOf(err) == http.StatusNotFound {
		return fmt.Errorf("%w: %w", control.ErrUnknownStation, err)
	}

	if err != nil {
		return fmt.Errorf("find the station: %w", err)
	}

	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: OpenCPO Core sends no command to a station of "+
			"OCPP %s", control.ErrNotSupported, station.OCPPVersion)
	}

	err = t.send(ctx, http.MethodPost, chargerPath(stationID)+"/command",
		command{Action: action, Payload: payload}, nil)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// revoke makes the token Invalid, as one that OpenCPO Core never had.
func (t *Target) revoke(ctx context.Context, idToken string) error {
	err := t.send(ctx, http.MethodDelete,
		authPath+slash+url.PathEscape(idToken), nil, nil)
	if err != nil && statusOf(err) != http.StatusNotFound {
		return fmt.Errorf("revoke the id token: %w", err)
	}

	return nil
}

// storedToken is an id token in a list of OpenCPO Core.
type storedToken struct {
	ID  string `json:"id"`
	UID string `json:"uid"`
}

// setExpiry stores the last moment of the token. That call takes the id that
// OpenCPO Core gave the token.
func (t *Target) setExpiry(
	ctx context.Context,
	idToken, expiry string,
) error {
	var list struct {
		Tokens []storedToken `json:"tokens"`
	}

	query := url.Values{"search": {idToken}, "limit": {"500"}}

	err := t.send(
		ctx, http.MethodGet, tokensPath+"?"+query.Encode(), nil, &list)
	if err != nil {
		return fmt.Errorf("find the id token: %w", err)
	}

	for _, stored := range list.Tokens {
		if stored.UID != idToken {
			continue
		}

		err = t.send(ctx, http.MethodPut,
			tokensPath+slash+url.PathEscape(stored.ID),
			map[string]string{"valid_until": expiry}, nil)
		if err != nil {
			return fmt.Errorf("store the expiry date: %w", err)
		}

		return nil
	}

	return fmt.Errorf("%w: OpenCPO Core does not list the id token %q",
		control.ErrCSMSRefused, idToken)
}

// refusal is an answer of OpenCPO Core that is not a success.
type refusal struct {
	body   string
	status int
}

// Error implements error.
func (r *refusal) Error() string {
	return fmt.Sprintf("HTTP %d: %s", r.status, r.body)
}

// Unwrap makes a refusal an [control.ErrCSMSRefused].
func (*refusal) Unwrap() error { return control.ErrCSMSRefused }

// statusOf returns the HTTP status of a refusal, and 0 for another error.
func statusOf(err error) int {
	if refused, found := errors.AsType[*refusal](err); found {
		return refused.status
	}

	return noStatus
}

// noStatus is the status of an error that is not an answer.
const noStatus = 0

// send sends body as JSON, and reads the answer into result. Both may be nil.
func (t *Target) send(
	ctx context.Context,
	method, path string,
	body, result any,
) error {
	req, err := t.request(ctx, method, path, body)
	if err != nil {
		return err
	}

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

	if resp.StatusCode != http.StatusOK {
		return &refusal{status: resp.StatusCode, body: string(answer)}
	}

	return read(answer, result)
}

// request returns the request with body as JSON, if there is one.
func (t *Target) request(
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
		ctx, method, t.cfg.URL+path, bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", t.cfg.APIKey)

	return req, nil
}

// read reads the JSON answer into result, when it is not nil.
func read(answer []byte, result any) error {
	if result == nil {
		return nil
	}

	err := json.Unmarshal(answer, result)
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}
