package eveys

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// commandWait is how long SendCommand waits for an early refusal.
	// Octane gives a control call 10 seconds.
	commandWait = 2 * time.Second
	// passwordKey is the setting of a station that has its password.
	passwordKey = "AuthorizationKey"
	accepted    = "Accepted"
	// rebootRequired says that the station took the value, and uses it after
	// its next start (OCPP 1.6 section 7.22, ConfigurationStatus).
	rebootRequired = "RebootRequired"
	// stationsPath is the path of the stations.
	stationsPath = "/api/v1/charge-points/"

	// passwordProfiles is the highest security profile without a client
	// certificate. A TLS proxy in front of the gateway makes profile 2 of
	// profile 1.
	passwordProfiles = 2
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("eveys: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests to the gateway. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// URL is the address of the REST API of the gateway. Required.
	URL string
	// Token is one of the tokens in EVEYS_OCPP_REST_INBOUND_TOKENS of the
	// gateway. Required.
	Token string
	// BackendToken is EVEYS_OCPP_BACKEND_TOKEN of the gateway, which it sends
	// to [Target.Backend]. Required.
	BackendToken string
}

// Target does the operator steps of Octane for the gateway of Eveys. It is the
// backend of the gateway too, see [Target.Backend].
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// stations has the BootNotification answer of each registered station.
	stations map[string]control.BootNotification
	// tokens has each id token that a step has set.
	tokens map[string]control.IDToken
	cfg    Config
	mu     sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL %q is not an absolute URL",
			ErrConfig, cfg.URL)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil ||
		cfg.Token == "" || cfg.BackendToken == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		stations: map[string]control.BootNotification{},
		tokens:   map[string]control.IDToken{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation lets the backend admit the station, and sets or deletes its
// password in the gateway.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	err := checkStation(station)
	if err != nil {
		return err
	}

	if station.BasicAuthPassword == nil {
		err = t.deletePassword(ctx, stationID)
	} else {
		err = t.setPassword(ctx, stationID, *station.BasicAuthPassword)
	}

	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	_, known := t.stations[stationID]
	if !known {
		t.stations[stationID] = acceptedBoot()
	}

	return nil
}

// checkStation refuses what the gateway cannot store.
func checkStation(station control.Station) error {
	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: the gateway has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	}

	if station.SecurityProfile > passwordProfiles {
		return fmt.Errorf("%w: the gateway reads no client certificate",
			control.ErrNotSupported)
	}

	if station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: the gateway stores no names of a certificate",
			control.ErrNotSupported)
	}

	return nil
}

// SetBootNotification sets how the backend answers for the station.
func (t *Target) SetBootNotification(
	_ context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, known := t.stations[stationID]
	if !known {
		return fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
	}

	t.stations[stationID] = answer

	return nil
}

// ProvisionIDToken sets how the backend answers for the id token.
func (t *Target) ProvisionIDToken(
	_ context.Context,
	idToken string,
	token control.IDToken,
) error {
	if token.Type != "" || token.Account != nil {
		return fmt.Errorf("%w: the gateway has only id tokens of OCPP 1.6",
			control.ErrNotSupported)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.tokens[idToken] = token

	return nil
}

// SendCommand asks the gateway to send the action to the station. The gateway
// does not store the new password in an AuthorizationKey, so SendCommand stores
// it when the station has accepted it.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	name, body, err := commandCall(action, payload)
	if err != nil {
		return err
	}

	if !t.known(stationID) {
		return fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
	}

	path := stationsPath + url.PathEscape(stationID) + "/commands/" + name

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.command(ctx, stationID, path, body)
		},
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// command sends a command, and stores a password that the station accepted.
func (t *Target) command(
	ctx context.Context,
	stationID, path string,
	body map[string]any,
) error {
	status, err := t.ask(ctx, http.MethodPost, path, body)
	if errors.Is(err, errNoAnswer) {
		// The gateway sent the command. The story reads on the wire that the
		// station did not answer.
		return nil
	}

	// The names of keys are the same in upper and lower case.
	key, isKey := body["key"].(string)
	password, isText := body["value"].(string)

	stored := status == accepted || status == rebootRequired

	if err == nil && isKey && isText && stored &&
		strings.EqualFold(key, passwordKey) {
		return t.setPassword(ctx, stationID, password)
	}

	return err
}

// known tells whether the station is registered.
func (t *Target) known(stationID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, known := t.stations[stationID]

	return known
}

// credentialsPath is the path of the password of a station.
func credentialsPath(stationID string) string {
	return stationsPath + url.PathEscape(stationID) + "/credentials"
}

// deletePassword deletes the password of the station, if it has one.
func (t *Target) deletePassword(ctx context.Context, stationID string) error {
	err := t.send(ctx, http.MethodDelete, credentialsPath(stationID), nil)
	if err != nil && !errors.Is(err, errNotFound) {
		return fmt.Errorf("delete the password: %w", err)
	}

	return nil
}

// setPassword stores the password of the station, given in hexadecimal digits.
func (t *Target) setPassword(
	ctx context.Context,
	stationID, encoded string,
) error {
	password, err := hex.DecodeString(encoded)
	if err != nil || !utf8.Valid(password) {
		return fmt.Errorf("%w: the gateway stores a password only as text",
			control.ErrNotSupported)
	}

	err = t.send(ctx, http.MethodPut, credentialsPath(stationID),
		map[string]string{"password": string(password)})
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("%w: the gateway stores no password for a station "+
			"that has never connected", control.ErrNotSupported)
	}

	if err != nil {
		return fmt.Errorf("store the password: %w", err)
	}

	return nil
}
