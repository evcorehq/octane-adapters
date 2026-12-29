package evtivity

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("evtivity: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required. Its Timeout bounds a command
	// too: EVtivity waits 35 seconds for a station.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// APIURL is the address of the REST API, for example http://api:7102.
	APIURL string
	// Email and Password are the ones of an operator with all permissions.
	// EVtivity locks an account for some time after wrong passwords.
	Email    string
	Password string
}

// Target implements [control.Target] for EVtivity.
type Target struct {
	control.Unsupported

	cfg Config

	mu    sync.Mutex
	token string
	// last is the id token that was provisioned last.
	last lastToken
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.APIURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: APIURL %q is not an absolute URL",
			ErrConfig, cfg.APIURL)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil ||
		cfg.Email == "" || cfg.Password == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.APIURL = strings.TrimSuffix(cfg.APIURL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		mu: sync.Mutex{}, token: "",
		last: lastToken{text: "", kind: ""},
	}, nil
}

// The onboarding statuses of a station.
const (
	onboardingPending = "pending"
	onboardingBlocked = "blocked"
)

// protocol16 is the protocol of a station of OCPP 1.6.
const protocol16 = "ocpp" + control.Version16

// station is a row of the station list.
type station struct {
	ID               string `json:"id"`
	StationID        string `json:"stationId"`
	OnboardingStatus string `json:"onboardingStatus"`
	OCPPProtocol     string `json:"ocppProtocol"`
	IsOnline         bool   `json:"isOnline"`
}

// RegisterStation makes the station known and accepted, with its security
// profile and its password. EVtivity changes the OCPP version of a known
// station by itself, when the station connects with another one. It gives a
// connected station no lower profile, so RegisterStation waits up to 10 seconds
// until EVtivity notices that the station disconnected.
//
// EVtivity compares no organizationName with the one of a client certificate,
// so RegisterStation ignores it. The stories then show what EVtivity does with
// a certificate of another organization.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	info control.Station,
) error {
	security, err := securityFields(info)
	if err != nil {
		return err
	}

	create := map[string]any{
		"stationId": stationID, "ocppProtocol": "ocpp" + info.OCPPVersion,
	}

	_, err = t.call(ctx, http.MethodPost, "/v1/stations", create, nil)
	if unless(err, codeStationExists) != nil {
		return fmt.Errorf("create the station: %w", err)
	}

	row, err := t.findStation(ctx, stationID)
	if err != nil {
		return err
	}

	err = t.accept(ctx, row)
	if err != nil {
		return err
	}

	err = t.setSecurity(ctx, row, security)
	if err != nil {
		return fmt.Errorf("set the security of the station: %w", err)
	}

	return nil
}

const (
	// disconnectWait is how long setSecurity waits until EVtivity notices that
	// a station closed its connection.
	disconnectWait = 10 * time.Second
	// disconnectPoll is the time between two requests meanwhile.
	disconnectPoll = 200 * time.Millisecond
)

// SetBootNotification sets the onboarding status of the station, which gives
// its BootNotification the answer: a pending station gets Pending, and a
// blocked one Rejected. EVtivity sends the interval of its settings, so it does
// not get the one of the answer. The stories accept each interval.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	row, err := t.findStation(ctx, stationID)
	if err != nil {
		return err
	}

	if answer.Status == ocpp16types.RegistrationStatusAccepted {
		return t.accept(ctx, row)
	}

	// Only a blocked station can become a pending one. EVtivity keeps a
	// deleted station as a blocked one.
	_, err = t.call(ctx, http.MethodDelete, stationPath(row), nil, nil)
	if err != nil {
		return fmt.Errorf("block the station: %w", err)
	}

	if answer.Status == ocpp16types.RegistrationStatusRejected {
		return nil
	}

	return t.transition(ctx, row, "unblock", codeNotBlocked)
}

// setSecurity sets the security profile and the password of the station.
// EVtivity gives a connected station no lower profile, and notices only after a
// moment that a station disconnected. So setSecurity asks again until then.
func (t *Target) setSecurity(
	ctx context.Context,
	row station,
	security map[string]any,
) error {
	_, err := t.call(ctx, http.MethodPatch, stationPath(row), security, nil)

	ctx, cancel := context.WithTimeout(ctx, disconnectWait)
	defer cancel()

	for hasCode(err, codeDowngrade) {
		refused := err

		pause(ctx, disconnectPoll)

		_, err = t.call(ctx, http.MethodPatch, stationPath(row), security, nil)
		if err != nil && ctx.Err() != nil {
			return refused
		}
	}

	return err
}

// pause waits for the duration, or until the context ends.
func pause(ctx context.Context, duration time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(duration):
	}
}

// securityFields are the members of a station that set its security.
func securityFields(info control.Station) (map[string]any, error) {
	fields := map[string]any{"securityProfile": info.SecurityProfile}

	if info.SerialNumber != "" {
		fields["serialNumber"] = info.SerialNumber
	}

	if info.BasicAuthPassword == nil {
		return fields, nil
	}

	password := *info.BasicAuthPassword

	if info.OCPPVersion == control.Version16 {
		var err error

		password, err = passwordText(password)
		if err != nil {
			return nil, err
		}
	}

	fields["password"] = password

	return fields, nil
}

// passwordCharacters matches a password that EVtivity takes.
var passwordCharacters = regexp.MustCompile(`^[a-zA-Z0-9*\-_=:+|@.]+$`)

// passwordText gives the text of a password of OCPP 1.6, which the contract and
// the key AuthorizationKey hold in hexadecimal form.
func passwordText(password string) (string, error) {
	text, err := hex.DecodeString(password)
	if err != nil || !passwordCharacters.Match(text) {
		return "", fmt.Errorf("%w: EVtivity stores a password as text, with "+
			"the characters of a passwordString of OCPP 2.1",
			control.ErrNotSupported)
	}

	return string(text), nil
}

// findStation returns the row of the station.
func (t *Target) findStation(
	ctx context.Context,
	stationID string,
) (station, error) {
	rows, err := find(ctx, t, "/v1/stations", stationID,
		func(row station) bool { return row.StationID == stationID })
	if err != nil {
		return station{}, fmt.Errorf("find the station: %w", err)
	}

	for _, row := range rows {
		return row, nil
	}

	return station{}, fmt.Errorf("%w: %s", control.ErrUnknownStation, stationID)
}

func stationPath(row station) string {
	return "/v1/stations/" + url.PathEscape(row.ID)
}

// accept brings a station that is blocked or that waits for an approval to
// the status "accepted".
func (t *Target) accept(ctx context.Context, row station) error {
	if row.OnboardingStatus == onboardingBlocked {
		err := t.transition(ctx, row, "unblock", codeNotBlocked)
		if err != nil {
			return err
		}

		row.OnboardingStatus = onboardingPending
	}

	if row.OnboardingStatus != onboardingPending {
		return nil
	}

	return t.transition(ctx, row, "approve", codeNotPending)
}

// transition changes the onboarding status of the station. The answer with the
// code says that the station has the status already.
func (t *Target) transition(
	ctx context.Context,
	row station,
	name, done string,
) error {
	_, err := t.call(ctx, http.MethodPost, stationPath(row)+"/"+name, nil, nil)
	if unless(err, done) != nil {
		return fmt.Errorf("%s the station: %w", name, err)
	}

	return nil
}
