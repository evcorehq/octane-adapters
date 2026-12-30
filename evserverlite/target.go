package evserverlite

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	accepted    = "Accepted"
	resetAction = "Reset"

	stationsPath = "/stations"
	securityPath = "/security"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("evserverlite: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each change of a password, which ends
	// after SendCommand has returned. Required.
	CommandDone func(stationID, action string, err error)
	// URL is the address of the server, without /api/v1. Required.
	URL string
	// Tenant is the short name of the workspace. It is also in the address for
	// stations. Required.
	Tenant string
	// Email and Password are the ones of an administrator. Required.
	Email    string
	Password string
}

// Target does the operator steps of Octane through the REST API of EV
// Supervision Lite.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	cfg Config
	// token is the access token of the last sign-in.
	token string
	// raising has the stations that get a new network profile.
	raising sync.Map
	mu      sync.Mutex
}

var _ control.PasswordMaker = (*Target)(nil)

// newStation is a station to create.
type newStation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"ocppProtocol"`
}

// changedStation is a station with other values. The server keeps the protocol
// when it is not set.
type changedStation struct {
	Name       string `json:"name"`
	Protocol   string `json:"ocppProtocol,omitempty"`
	BootPolicy string `json:"bootPolicy"`
	Enabled    bool   `json:"enabled"`
}

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL is not an absolute URL", ErrConfig)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil || cfg.Tenant == "" ||
		cfg.Email == "" || cfg.Password == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg, token: "",
		raising: sync.Map{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation is [Target.RegisterStationPassword] without the password.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	_, err := t.RegisterStationPassword(ctx, stationID, station)

	return err
}

// RegisterStationPassword creates the station anew, so nothing of an earlier
// one is left. The server makes a password for each station. It is returned
// when the station must have one: 20 bytes in hexadecimal digits, which is the
// form of both versions of OCPP.
//
// The server compares the commonName of a client certificate with the identity
// of the station, so the serial number and the organization have no place.
func (t *Target) RegisterStationPassword(
	ctx context.Context,
	stationID string,
	station control.Station,
) (string, error) {
	if station.OCPPVersion == control.Version21 {
		return "", fmt.Errorf("%w: the server has no OCPP 2.1",
			control.ErrNotSupported)
	}

	secret, err := t.create(ctx, newStation{
		ID: stationID, Name: stationID, Protocol: station.OCPPVersion,
	})
	if err != nil {
		return "", err
	}

	t.raising.Delete(stationID)

	err = t.change(ctx, stationID, changedStation{
		Name: stationID, Protocol: station.OCPPVersion, BootPolicy: accepted,
		Enabled: true,
	})
	if err != nil {
		return "", err
	}

	err = t.send(ctx, http.MethodPut, stationPath(stationID)+securityPath,
		security{
			Slot: nil, Interface: "", Profile: station.SecurityProfile,
			SendToStation: false,
		}, nil)
	if err != nil || station.BasicAuthPassword == nil {
		return "", err
	}

	return secret, nil
}

// SetBootNotification sets the boot policy of the station. The server answers
// with the interval of its settings, so the interval of answer has no place.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	return t.change(ctx, stationID, changedStation{
		Name: stationID, Protocol: "", BootPolicy: answer.Status.String(),
		Enabled: true,
	})
}

// change gives the station other values.
func (t *Target) change(
	ctx context.Context,
	stationID string,
	values changedStation,
) error {
	return unknownStation(t.send(
		ctx, http.MethodPut, stationPath(stationID), values, nil))
}

// unknownStation says that it is the station that the server does not have.
func unknownStation(err error) error {
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("%w: %w", control.ErrUnknownStation, err)
	}

	return err
}

// stationPath returns the address of a station in the API.
func stationPath(stationID string) string {
	return stationsPath + "/" + url.PathEscape(stationID)
}

// create creates the station, and returns its password. It deletes a station
// with the same identity first.
func (t *Target) create(
	ctx context.Context,
	station newStation,
) (string, error) {
	var answer provisioned

	err := t.send(ctx, http.MethodPost, stationsPath, station, &answer)
	if !errors.Is(err, errConflict) {
		return answer.Secret, err
	}

	err = t.send(ctx, http.MethodDelete, stationPath(station.ID), nil, nil)
	if err != nil {
		return "", err
	}

	err = t.send(ctx, http.MethodPost, stationsPath, station, &answer)

	return answer.Secret, err
}
