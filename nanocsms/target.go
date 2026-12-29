package nanocsms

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
	// accepted is the only status that nano-csms gives a station and an id
	// token.
	accepted = "Accepted"
	// callPath is the path for each command.
	callPath = "/api/call"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("nanocsms: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// URL is the address of nano-csms. Required.
	URL string
}

// Target does the operator steps of Octane through the API of nano-csms.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// registered holds the ids of the stations of RegisterStation. nano-csms
	// does not know a station before it connects.
	registered map[string]bool
	cfg        Config
	mu         sync.Mutex
}

var _ control.Target = (*Target)(nil)

// command is the body of a command.
type command struct {
	StationID string          `json:"identity"`
	Action    string          `json:"action"`
	Payload   json.RawMessage `json:"payload"`
}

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

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		registered: map[string]bool{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation returns nil for a station that nano-csms takes, which is each
// one of OCPP 1.6 without security.
func (t *Target) RegisterStation(
	_ context.Context,
	stationID string,
	station control.Station,
) error {
	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: nano-csms has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	}

	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: nano-csms does not check who a station is",
			control.ErrNotSupported)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.registered[stationID] = true

	return nil
}

// SetBootNotification returns nil for the status Accepted, the only one that
// nano-csms answers with.
func (*Target) SetBootNotification(
	_ context.Context,
	_ string,
	answer control.BootNotification,
) error {
	if answer.Status.String() != accepted || answer.Interval != nil {
		return fmt.Errorf("%w: nano-csms accepts each station, with one "+
			"heartbeat interval for all", control.ErrNotSupported)
	}

	return nil
}

// ProvisionIDToken returns nil for an Accepted id token, because nano-csms
// accepts each one.
func (*Target) ProvisionIDToken(
	_ context.Context,
	_ string,
	token control.IDToken,
) error {
	if token.Status != accepted || token.ExpiryDate != nil ||
		token.Type != "" || token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: nano-csms answers only Accepted for an id "+
			"token, with nothing else", control.ErrNotSupported)
	}

	return nil
}

// SendCommand asks nano-csms to send the action to the station.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	if !isAction(action) {
		return fmt.Errorf("%w: nano-csms has no schema for %s",
			control.ErrNotSupported, action)
	}

	if !t.known(stationID) {
		return fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
	}

	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.call(ctx, command{
				StationID: stationID, Action: action, Payload: payload,
			})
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

// isAction reports whether nano-csms has a schema for the action. It has the
// ones that a central system sends in OCPP 1.6, without the Security
// Whitepaper.
func isAction(action string) bool {
	switch action {
	case "CancelReservation", "ChangeAvailability", "ChangeConfiguration",
		"ClearCache", "ClearChargingProfile", "DataTransfer",
		"GetCompositeSchedule", "GetConfiguration", "GetDiagnostics",
		"GetLocalListVersion", "RemoteStartTransaction",
		"RemoteStopTransaction", "ReserveNow", "Reset", "SendLocalList",
		"SetChargingProfile", "TriggerMessage", "UnlockConnector",
		"UpdateFirmware":
		return true
	default:
		return false
	}
}

// call sends one command to the API.
func (t *Target) call(ctx context.Context, sent command) error {
	body, err := json.Marshal(sent)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, t.cfg.URL+callPath, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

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

	return result(resp.StatusCode, answer)
}

// result turns the answer of nano-csms into an error of package control.
func result(status int, answer []byte) error {
	switch status {
	case http.StatusOK, http.StatusBadGateway:
		// With 502 nano-csms sent the command. The station answered it with a
		// CALLERROR, or not at all: the story reads that on the wire.
		return nil
	default:
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, status, answer)
	}
}
