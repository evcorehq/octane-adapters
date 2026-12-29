package codetics

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

// commandWait is how long SendCommand waits for an early refusal. Octane gives
// a control call 10 seconds.
const commandWait = 2 * time.Second

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("codetics: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// APIURL is the address of the HTTP API, without /api/v1. Required.
	APIURL string
	// APIToken is API_TOKEN of the CSMS. Empty: the API needs no token.
	APIToken string
	// CostMode is how each station shows the cost: None, Central or Local.
	// Empty: Central, and Local for a station that gets a tariff.
	CostMode string
}

// Target does the operator steps of Octane through the API of Codetics OCPP.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// changed holds each station that got a command for its settings since its
	// registration. The key is the id of the station.
	changed sync.Map
	// last holds the id of the station that registered last.
	last atomic.Value
	cfg  Config
}

var _ control.Target = (*Target)(nil)

// station is a station of the API.
//
//nolint:tagliatelle // the names of the API
type station struct {
	Identity        string   `json:"ocpp_identity"`
	Name            string   `json:"name"`
	BootPolicy      string   `json:"boot_policy"`
	CostMode        string   `json:"cost_mode,omitempty"`
	AllowedVersions []string `json:"allowed_versions"`
	SecurityProfile int      `json:"security_profile"`
}

// password is the password of a station: text, or bytes as hexadecimal digits.
// Without both, the CSMS clears the password.
//
//nolint:tagliatelle // the names of the API
type password struct {
	Text *string `json:"password,omitempty"`
	Hex  *string `json:"password_hex,omitempty"`
}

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

	return &Target{
		Unsupported: control.Unsupported{}, changed: sync.Map{},
		last: atomic.Value{}, cfg: cfg,
	}, nil
}

// RegisterStation creates the station, or updates it when it exists. The CSMS
// then accepts its BootNotification.
//
// A station that got a command for its settings is deleted first. The CSMS
// remembers those settings, but the station that registers has its first ones
// again. No other call makes the CSMS forget them, and it refuses a station
// that connects without the password of an earlier SetNetworkProfile.
//
// The CSMS has one organization for all stations (OCPP_CSO_NAME), and compares
// the commonName of a client certificate with the identity of the station. So
// the organization and the serial number have no place.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	wanted control.Station,
) error {
	body := station{
		Identity: stationID, Name: stationID, BootPolicy: "Accepted",
		CostMode:        cmp.Or(t.cfg.CostMode, costCentral),
		AllowedVersions: []string{wanted.OCPPVersion},
		SecurityProfile: wanted.SecurityProfile,
	}

	err := t.forgetSettings(ctx, stationID)
	if err != nil {
		return err
	}

	err = t.send(ctx, http.MethodPatch, stationPath(stationID), body, nil)
	if errors.Is(err, control.ErrUnknownStation) {
		err = t.send(ctx, http.MethodPost, "/stations", body, nil)
	}

	if err != nil {
		return err
	}

	err = t.setUp(ctx, stationID, wanted, body.CostMode)
	if err != nil {
		return err
	}

	t.last.Store(stationID)

	return nil
}

// SetBootNotification sets the status that the CSMS answers with. The CSMS
// sends each station the interval of its settings, so the interval of answer
// has no place. The stories accept each interval.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	return t.send(ctx, http.MethodPatch, stationPath(stationID),
		map[string]string{"boot_policy": string(answer.Status)}, nil)
}

// SendCommand asks the CSMS to send the action to the station. The CSMS answers
// after the station has answered, so the call goes on in the background.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	switch action {
	case "ChangeConfiguration", "SetNetworkProfile", "SetVariables":
		t.changed.Store(stationID, true)
	case "SetDefaultTariff":
		// The station calculates the cost.
		err := t.setCostMode(ctx, stationID, costLocal)
		if err != nil {
			return err
		}
	default:
	}

	return t.command(ctx, stationID, action,
		func(ctx context.Context) error {
			return t.sendAction(ctx, stationID, action, payload)
		})
}

// setUp gives a station that exists its password, and a tariff when the CSMS
// calculates the cost. OCPP 1.6 has no tariff.
func (t *Target) setUp(
	ctx context.Context,
	stationID string,
	wanted control.Station,
	costMode string,
) error {
	secret := password{Text: wanted.BasicAuthPassword, Hex: nil}
	if wanted.OCPPVersion == control.Version16 {
		secret = password{Text: nil, Hex: wanted.BasicAuthPassword}
	}

	err := t.send(ctx, http.MethodPut,
		stationPath(stationID)+"/password", secret, nil)
	if err != nil || costMode != costCentral ||
		wanted.OCPPVersion == control.Version16 {
		return err
	}

	return t.setDefaultTariff(ctx, stationID)
}

// command runs a request that makes the CSMS send action to the station. The
// CSMS answers after the station.
func (t *Target) command(
	ctx context.Context,
	stationID, action string,
	request func(ctx context.Context) error,
) error {
	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			err := request(ctx)
			if errors.Is(err, errStationAnswer) {
				return nil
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

// forgetSettings deletes the station when a command changed its settings.
func (t *Target) forgetSettings(ctx context.Context, stationID string) error {
	if _, changed := t.changed.Load(stationID); !changed {
		return nil
	}

	err := t.send(ctx, http.MethodDelete, stationPath(stationID), nil, nil)
	if err != nil && !errors.Is(err, control.ErrUnknownStation) {
		return err
	}

	t.changed.Delete(stationID)

	return nil
}

// stationPath returns the address of a station in the API.
func stationPath(stationID string) string {
	return "/stations/" + url.PathEscape(stationID)
}

// defaultTariff is what the CSMS calculates the cost with. Without a tariff a
// transaction has no cost for the CSMS.
const defaultTariff = "octane-default"

// setDefaultTariff gives the station a tariff. The CSMS keeps it to itself,
// because it calculates the cost at this station.
func (t *Target) setDefaultTariff(ctx context.Context, stationID string) error {
	tariff := json.RawMessage(`{"tariffId":"` + defaultTariff + `",` +
		`"currency":"EUR","energy":{"prices":[{"priceKwh":0.25}]}}`)

	err := t.send(
		ctx, http.MethodPut, "/tariffs/"+defaultTariff, tariff, nil)
	if err != nil {
		return fmt.Errorf("store the default tariff: %w", err)
	}

	err = t.send(ctx, http.MethodPost, stationPath(stationID)+"/tariffs",
		map[string]string{"tariff_id": defaultTariff}, nil)
	if err != nil {
		return fmt.Errorf("set the default tariff: %w", err)
	}

	return nil
}
