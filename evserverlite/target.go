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
	// noSecurity is the security profile of a station without one.
	noSecurity = 0

	accepted = "Accepted"

	stationsPath = "/stations"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("evserverlite: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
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
	mu    sync.Mutex
}

var _ control.Target = (*Target)(nil)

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

// security is the security profile that a station must use.
type security struct {
	Profile int `json:"securityProfile"`
	// SendToStation asks the server to tell the station about it.
	SendToStation bool `json:"sendToStation"`
}

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL is not an absolute URL", ErrConfig)
	}

	if cfg.HTTPClient == nil || cfg.Tenant == "" || cfg.Email == "" ||
		cfg.Password == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg, token: "",
		mu: sync.Mutex{},
	}, nil
}

// RegisterStation creates the station, or changes it when it exists. The server
// then accepts its BootNotification, and asks it for no password.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	if station.OCPPVersion == control.Version21 {
		return fmt.Errorf("%w: the server has no OCPP 2.1",
			control.ErrNotSupported)
	}

	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: the server makes the password of a station",
			control.ErrNotSupported)
	}

	err := t.send(ctx, http.MethodPost, stationsPath, newStation{
		ID: stationID, Name: stationID, Protocol: station.OCPPVersion,
	}, nil)
	if err != nil && !errors.Is(err, errConflict) {
		return err
	}

	err = t.change(ctx, stationID, changedStation{
		Name: stationID, Protocol: station.OCPPVersion, BootPolicy: accepted,
		Enabled: true,
	})
	if err != nil {
		return err
	}

	return t.send(ctx, http.MethodPut, stationPath(stationID)+"/security",
		security{Profile: noSecurity, SendToStation: false}, nil)
}

// SetBootNotification sets the boot policy of the station.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	if answer.Interval != nil {
		return fmt.Errorf("%w: the server sends a ChangeConfiguration for a "+
			"new interval", control.ErrNotSupported)
	}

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
