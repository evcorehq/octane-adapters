package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	// accepted is the status that the OCPP integration gives each id token
	// when its settings name no other one.
	accepted = "Accepted"
	// unavailable is the state of an entity of a station that is not connected.
	unavailable = "unavailable"
	// noWait is no time to wait.
	noWait = 0
	// notFound is the index of slices.IndexFunc without a result.
	notFound = -1
	// commandWait is how long SendCommand waits for an early refusal. The
	// station answers after it, and Home Assistant waits only one second for
	// the answer to GetCompositeSchedule.
	commandWait = 500 * time.Millisecond
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("homeassistant: invalid configuration")

// safeName matches the station ids of which each character has one place in the
// name of an entity.
var safeName = regexp.MustCompile(`^[A-Za-z0-9]+([_-][A-Za-z0-9]+)*$`)

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// Logger gets the errors of commands that come after the control call has
	// ended. Required.
	Logger *slog.Logger
	// URL is the address of Home Assistant. Required.
	URL string
	// Token is a long-lived access token of an administrator. Required.
	Token string
	// StateWait is how long SendCommand waits until Home Assistant shows that
	// the station is connected, or that a transaction runs. Octane gives a
	// control call 10 seconds. Required.
	StateWait time.Duration
}

// Target does the operator steps of Octane through the REST API of Home
// Assistant.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// client follows no redirect, which could take the access token to another
	// address, or to one without TLS.
	client *http.Client
	cfg    Config
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL is not an absolute URL", ErrConfig)
	}

	if cfg.HTTPClient == nil || cfg.Logger == nil || cfg.Token == "" ||
		cfg.StateWait <= noWait {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	client := *cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &Target{
		Unsupported: control.Unsupported{}, client: &client, cfg: cfg,
	}, nil
}

// RegisterStation returns nil for a charger without security that Home
// Assistant already has. Home Assistant adds a new one only after it has
// connected, when a person fills in a form.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: Home Assistant has no API for the security of "+
			"a charger", control.ErrNotSupported)
	}

	_, err := t.stationState(ctx, stationID)
	if errors.Is(err, control.ErrUnknownStation) {
		return fmt.Errorf("%w: add the charger %q to Home Assistant first",
			control.ErrNotSupported, stationID)
	}

	return err
}

// ProvisionIDToken returns nil for an Accepted id token, because the OCPP
// integration accepts each one that its settings do not name. Home Assistant
// has no API that tells which ones they name.
func (*Target) ProvisionIDToken(
	_ context.Context,
	_ string,
	token control.IDToken,
) error {
	if token.Status != accepted || token.ExpiryDate != nil ||
		token.Type != "" || token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: Home Assistant has id tokens only in its "+
			"configuration file", control.ErrNotSupported)
	}

	return nil
}

// SendCommand runs the action of Home Assistant that sends the command to the
// station.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	sent, err := parse(payload)
	if err != nil {
		return err
	}

	wanted, found := sent.service(stationID, action)
	if !found {
		return fmt.Errorf("%w: Home Assistant has no action that sends %s %s",
			control.ErrNotSupported, action, payload)
	}

	err = t.waitForStation(ctx, stationID)
	if err != nil {
		return err
	}

	err = t.findEntity(ctx, stationID, wanted)
	if err != nil {
		return err
	}

	return t.run(ctx, stationID, action, wanted)
}

// run runs an action of Home Assistant, which answers after the station has
// answered.
func (t *Target) run(
	ctx context.Context,
	stationID, action string,
	wanted service,
) error {
	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.post(ctx, wanted)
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

// stationState returns the state of the reset button, which each charger of the
// OCPP integration has.
func (t *Target) stationState(
	ctx context.Context,
	stationID string,
) (string, error) {
	if !safeName.MatchString(stationID) {
		return "", fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
	}

	state, err := t.entity(ctx, resetButton(stationID))
	if errors.Is(err, errNoEntity) {
		return "", fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
	}

	return state, err
}

// waitForStation returns nil when Home Assistant shows that the station is
// connected.
func (t *Target) waitForStation(ctx context.Context, stationID string) error {
	return t.waitFor(ctx, func(ctx context.Context) error {
		state, err := t.stationState(ctx, stationID)
		if err != nil {
			return err
		}

		if state == unavailable {
			return fmt.Errorf("%w: the station %q is not connected",
				errNotYet, stationID)
		}

		return nil
	})
}

// findEntity puts the entity of the service in its data.
func (t *Target) findEntity(
	ctx context.Context,
	stationID string,
	wanted service,
) error {
	if wanted.transaction != "" {
		return t.findTransaction(ctx, stationID, wanted)
	}

	var missing error

	for _, name := range wanted.entities {
		_, err := t.entity(ctx, name)
		if !errors.Is(err, errNoEntity) {
			wanted.data[entityData] = name

			return err
		}

		missing = fmt.Errorf("%w: Home Assistant has no %s",
			control.ErrNotSupported, name)
	}

	return missing
}

// findTransaction puts the switch of the connector that has the transaction in
// the data of the service. Home Assistant stops the transaction of a connector.
func (t *Target) findTransaction(
	ctx context.Context,
	stationID string,
	wanted service,
) error {
	err := t.waitFor(ctx, func(ctx context.Context) error {
		states, err := t.states(ctx)
		if err != nil {
			return err
		}

		has := func(one entityState) bool {
			return one.State == wanted.transaction &&
				isTransaction(stationID, one.ID, states)
		}

		index := slices.IndexFunc(states, has)
		if index == notFound {
			return fmt.Errorf("%w: no connector has the transaction %s",
				errNotYet, wanted.transaction)
		}

		wanted.data[entityData] = chargeSwitch(states[index].ID)

		return nil
	})

	if errors.Is(err, errNotYet) {
		return fmt.Errorf("%w: Home Assistant stops only a transaction that "+
			"it shows: %w", control.ErrNotSupported, err)
	}

	return err
}
