package ocppmanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	// accepted is the status of a charger and of an id token that may charge.
	accepted = "Accepted"
	// blocked is the status that OCPP Manager gives an id token that has no
	// authorization.
	blocked = "Blocked"
	// commandWait is how long SendCommand waits for an early refusal. Octane
	// gives a control call 10 seconds.
	commandWait = 2 * time.Second
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("ocppmanager: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// Logger gets the errors of commands that come after the control call has
	// ended. Required.
	Logger *slog.Logger
	// URL is the address of OCPP Manager. Required.
	URL string
}

// Target does the operator steps of Octane through the REST API of OCPP
// Manager.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// granted has the Accepted id tokens and their expiry date, for a station
	// that comes later. OCPP Manager authorizes an id token for one charger.
	granted map[string]*string
	cfg     Config
	mu      sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL is not an absolute URL", ErrConfig)
	}

	if cfg.HTTPClient == nil || cfg.Logger == nil {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		granted: map[string]*string{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation adds the station as an Accepted charger, and authorizes the
// id tokens of ProvisionIDToken for it.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: OCPP Manager has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	}

	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: OCPP Manager does not check who a station is",
			control.ErrNotSupported)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	added, err := t.addCharger(ctx, stationID)
	if err != nil {
		return fmt.Errorf("add the charger: %w", err)
	}

	for idToken, expiry := range t.granted {
		err = t.authorize(ctx, idToken, []charger{added}, expiry)
		if err != nil {
			return err
		}
	}

	return nil
}

// SetBootNotification sets the status of the charger, which is the answer to
// its BootNotification.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	if answer.Interval != nil {
		return fmt.Errorf("%w: OCPP Manager has one heartbeat interval for "+
			"all stations", control.ErrNotSupported)
	}

	found, err := t.charger(ctx, stationID)
	if err != nil {
		return err
	}

	return t.setStatus(ctx, found, answer.Status.String())
}

// ProvisionIDToken authorizes an Accepted id token for each charger, and takes
// the authorizations of a Blocked one away.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	if token.Type != "" || token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: OCPP Manager has no groups, types or accounts",
			control.ErrNotSupported)
	}

	switch {
	case token.Status == accepted:
	case token.Status == blocked && token.ExpiryDate == nil:
	default:
		return fmt.Errorf("%w: OCPP Manager answers Accepted, or Blocked "+
			"without an expiry date", control.ErrNotSupported)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if token.Status == blocked {
		return t.revoke(ctx, idToken)
	}

	return t.grant(ctx, idToken, token)
}

// SendCommand asks OCPP Manager for one of the two commands that it has.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	sent, err := parse(action, payload)
	if err != nil {
		return err
	}

	found, err := t.charger(ctx, stationID)
	if err != nil {
		return err
	}

	path := fmt.Sprintf("%s/%d/reset", chargerPath, found.ID)

	if action == unlock {
		path, err = t.unlockPath(ctx, found, *sent.Connector)
		if err != nil {
			return err
		}
	}

	return t.run(ctx, stationID, action, path, reset{Type: sent.Type})
}

// run sends the command. OCPP Manager answers after the station has answered.
func (t *Target) run(
	ctx context.Context,
	stationID, action, path string,
	body reset,
) error {
	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.send(ctx, http.MethodPost, path, body, nil)
		},
		func(err error) {
			if err != nil {
				t.cfg.Logger.Warn("the command failed", "station", stationID,
					"action", action, "error", err)
			}
		})
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}
