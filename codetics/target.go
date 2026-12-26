package codetics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/evcorehq/octane-adapters/control"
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
	// Empty: the CSMS decides.
	CostMode string
}

// Target does the operator steps of Octane through the API of Codetics OCPP.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	cfg Config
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
	// Password is text, and PasswordHex the same in hexadecimal digits. The
	// CSMS takes one of them.
	Password    *string `json:"password,omitempty"`
	PasswordHex *string `json:"password_hex,omitempty"`
}

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.APIURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: APIURL %q is not an absolute URL",
			ErrConfig, cfg.APIURL)
	}

	cfg.APIURL = strings.TrimSuffix(cfg.APIURL, "/")

	return &Target{Unsupported: control.Unsupported{}, cfg: cfg}, nil
}

// RegisterStation creates the station. It deletes a station with the same id
// first, with all that the CSMS knows about it. No other call of the API clears
// a password that the CSMS sent to the station, and the CSMS then refuses a
// station that connects without one.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	wanted control.Station,
) error {
	if wanted.SerialNumber != "" || wanted.OrganizationName != "" {
		return fmt.Errorf(
			"%w: the serial number or the organization of a station",
			control.ErrNotSupported)
	}

	err := t.send(ctx, http.MethodDelete, stationPath(stationID), nil, nil)
	if err != nil && !errors.Is(err, control.ErrUnknownStation) {
		return err
	}

	body := station{
		Identity: stationID, Name: stationID, BootPolicy: "Accepted",
		CostMode: t.cfg.CostMode, AllowedVersions: []string{wanted.OCPPVersion},
		SecurityProfile: wanted.SecurityProfile,
		Password:        wanted.BasicAuthPassword, PasswordHex: nil,
	}
	if wanted.OCPPVersion == control.Version16 {
		body.Password, body.PasswordHex = nil, wanted.BasicAuthPassword
	}

	return t.send(ctx, http.MethodPost, "/stations", body, nil)
}

// SetBootNotification sets the status that the CSMS answers with.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	if answer.Interval != nil {
		return fmt.Errorf("%w: the interval of one station",
			control.ErrNotSupported)
	}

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
	path := stationPath(stationID) + "/ocpp/" + action

	err := control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.send(ctx, http.MethodPost, path, payload, nil)
		},
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// stationPath returns the address of a station in the API.
func stationPath(stationID string) string {
	return "/stations/" + url.PathEscape(stationID)
}
