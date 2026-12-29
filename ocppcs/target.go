package ocppcs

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
	"sync"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// commandWait is how long SendCommand waits for an early refusal.
	// Octane gives a control call 10 seconds.
	commandWait = 2 * time.Second
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 20
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	// accepted is the only status that OCPP CS gives an id token.
	accepted = "Accepted"
	// unlock is the command that OCPP CS changes before it sends it.
	unlock = "UnlockConnector"
	// firstConnector is the connector that it puts in it.
	firstConnector = 1
	// slash separates the parts of a path.
	slash = "/"
	// unknownAction starts the error for an action that OCPP CS has not.
	unknownAction = "Unknown "
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("ocppcs: invalid configuration")

// errNotFound means that the station has not connected to OCPP CS yet.
var errNotFound = fmt.Errorf("%w: station not found", control.ErrCSMSRefused)

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// URL is the address of OCPP CS. Required.
	URL string
}

// Target does the operator steps of Octane through the REST API of OCPP CS.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// registered holds the ids of the stations of RegisterStation. OCPP CS
	// does not know a station before it connects.
	registered map[string]bool
	cfg        Config
	mu         sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL %q is not an absolute URL",
			ErrConfig, cfg.URL)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, slash)

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		registered: map[string]bool{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation returns nil for a station that OCPP CS takes, which is each
// one of OCPP 1.6 and 2.0.1 without security.
func (t *Target) RegisterStation(
	_ context.Context,
	stationID string,
	station control.Station,
) error {
	switch {
	case station.OCPPVersion == control.Version21:
		return fmt.Errorf("%w: OCPP CS has no OCPP 2.1",
			control.ErrNotSupported)
	case station.SecurityProfile != noSecurity,
		station.BasicAuthPassword != nil,
		station.SerialNumber != "",
		station.OrganizationName != "":
		return fmt.Errorf("%w: OCPP CS does not check who a station is",
			control.ErrNotSupported)
	case strings.Contains(stationID, slash):
		return fmt.Errorf("%w: OCPP CS takes no station id with a slash",
			control.ErrNotSupported)
	default:
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.registered[stationID] = true

	return nil
}

// ProvisionIDToken returns nil for an Accepted id token, because OCPP CS
// accepts each one.
func (*Target) ProvisionIDToken(
	_ context.Context,
	_ string,
	token control.IDToken,
) error {
	if token.Status != accepted || token.ExpiryDate != nil ||
		token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: OCPP CS answers only Accepted for an id token, "+
			"with nothing else", control.ErrNotSupported)
	}

	return nil
}

// SendCommand asks OCPP CS to send the action to the station.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	err := checkConnector(action, payload)
	if err != nil {
		return err
	}

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			err := t.call(ctx, stationID, action, payload)
			if errors.Is(err, errNotFound) && !t.known(stationID) {
				return fmt.Errorf("%w: %w", control.ErrUnknownStation, err)
			}

			return err
		},
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// known tells whether the station is registered.
func (t *Target) known(stationID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.registered[stationID]
}

// checkConnector refuses an UnlockConnector of OCPP 2.0.1 that OCPP CS would
// send for another connector.
func checkConnector(action string, payload json.RawMessage) error {
	if action != unlock {
		return nil
	}

	var members struct {
		EVSEID      *int `json:"evseId"`
		ConnectorID int  `json:"connectorId"`
	}

	err := json.Unmarshal(payload, &members)
	if err != nil {
		return fmt.Errorf("%w: read the payload: %w",
			control.ErrNotSupported, err)
	}

	if members.EVSEID != nil && members.ConnectorID != firstConnector {
		return fmt.Errorf("%w: OCPP CS unlocks only connector 1 of an EVSE",
			control.ErrNotSupported)
	}

	return nil
}

// call sends the command, and waits until the station has answered.
func (t *Target) call(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	path := "/api/v1/ChargePoint/" + url.PathEscape(stationID) + slash +
		url.PathEscape(action)

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, t.cfg.URL+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return result(resp.StatusCode, body)
}

// apiError is why OCPP CS did not send a command.
type apiError struct {
	Message string `json:"message"`
}

// result turns the answer of OCPP CS into an error of package control. The
// answer of the station, also a CALLERROR, comes with the status 200.
func result(status int, body []byte) error {
	if status == http.StatusOK {
		return nil
	}

	var answer struct {
		Error apiError `json:"error"`
	}

	message := string(body)
	if json.Unmarshal(body, &answer) == nil && answer.Error.Message != "" {
		message = answer.Error.Message
	}

	reason := control.ErrCSMSRefused

	switch {
	case status == http.StatusNotFound:
		reason = errNotFound
	case status == http.StatusBadRequest &&
		strings.HasPrefix(message, unknownAction):
		reason = control.ErrNotSupported
	default:
	}

	return fmt.Errorf("%w: HTTP %d: %s", reason, status, message)
}
