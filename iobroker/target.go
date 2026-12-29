package iobroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// maxAnswerBytes bounds how much of an answer the adapter reads.
	maxAnswerBytes = 1 << 20
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	// accepted is the only status that ioBroker.ocpp gives each id token.
	accepted = "Accepted"
	// pollInterval is the time between two looks for a state.
	pollInterval = 250 * time.Millisecond
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("iobroker: invalid configuration")

// errNoState means that ioBroker has no such state.
var errNoState = fmt.Errorf("%w: ioBroker has no such state",
	control.ErrCSMSRefused)

// safeName matches the names that ioBroker keeps as they are in the id of a
// state.
var safeName = regexp.MustCompile(`^[A-Za-z0-9_:-]+$`)

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// URL is the address of ioBroker.simple-api. Required. When it asks for an
	// account, put the account in the URL, as in http://user:password@host.
	URL string
	// Instance is the instance of ioBroker.ocpp, such as "ocpp.0". Required.
	Instance string
	// StateWait is how long SendCommand waits for a state that ioBroker.ocpp
	// creates after the station has connected. Octane gives a control call 10
	// seconds.
	StateWait time.Duration
}

// Target does the operator steps of Octane through the states of ioBroker.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// registered holds the ids of the stations of RegisterStation.
	// ioBroker.ocpp does not know a station before it connects.
	registered map[string]bool
	cfg        Config
	mu         sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL is not an absolute URL", ErrConfig)
	}

	if cfg.HTTPClient == nil || cfg.Instance == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{}, cfg: cfg,
		registered: map[string]bool{}, mu: sync.Mutex{},
	}, nil
}

// RegisterStation returns nil for a station that ioBroker.ocpp takes, which is
// each one of OCPP 1.6 without security.
func (t *Target) RegisterStation(
	_ context.Context,
	stationID string,
	station control.Station,
) error {
	switch {
	case station.OCPPVersion != control.Version16:
		return fmt.Errorf("%w: ioBroker.ocpp has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	case station.SecurityProfile != noSecurity,
		station.BasicAuthPassword != nil,
		station.SerialNumber != "",
		station.OrganizationName != "":
		return fmt.Errorf("%w: ioBroker.ocpp has no security for one station",
			control.ErrNotSupported)
	case !safeName.MatchString(stationID):
		return fmt.Errorf("%w: ioBroker changes the station id %q",
			control.ErrNotSupported, stationID)
	default:
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.registered[stationID] = true

	return nil
}

// ProvisionIDToken returns nil for an Accepted id token, because ioBroker.ocpp
// accepts each one.
func (*Target) ProvisionIDToken(
	_ context.Context,
	_ string,
	token control.IDToken,
) error {
	if token.Status != accepted || token.ExpiryDate != nil ||
		token.Type != "" || token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: ioBroker.ocpp answers only Accepted for an id "+
			"token, with nothing else", control.ErrNotSupported)
	}

	return nil
}

// SendCommand changes the state that makes ioBroker.ocpp send the action to the
// station.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	wanted, err := changeFor(action, payload)
	if err != nil {
		return err
	}

	device, err := t.device(ctx, stationID)
	if err != nil {
		return err
	}

	target := device + "." + wanted.state

	err = t.waitFor(ctx, target)
	if errors.Is(err, errNoState) {
		return fmt.Errorf("%w: ioBroker.ocpp has no state %s for %s",
			control.ErrNotSupported, target, action)
	}

	if err != nil {
		return err
	}

	query := url.Values{"value": {wanted.value}}
	if wanted.text {
		// Without it, ioBroker turns "060" into 60.
		query.Set("type", "string")
	}

	err = t.get(ctx,
		"/set/"+url.PathEscape(target)+"?"+query.Encode(), new(state))
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// state is a state of ioBroker.
type state struct {
	Value any `json:"val"`
}

// device returns the start of the ids of the states of a connected station.
func (t *Target) device(
	ctx context.Context,
	stationID string,
) (string, error) {
	var connected state

	// The slash is there unless ioBroker.ocpp has the option to remove it.
	found := t.cfg.Instance + "./" + stationID

	err := t.get(ctx, connectedPath(found), &connected)
	if errors.Is(err, errNoState) {
		found = t.cfg.Instance + "." + stationID
		err = t.get(ctx, connectedPath(found), &connected)
	}

	switch {
	case errors.Is(err, errNoState):
		return "", t.notThere(stationID)
	case err != nil:
		return "", fmt.Errorf("find the station: %w", err)
	case connected.Value != any(true):
		return "", fmt.Errorf("%w: the station %q is not connected",
			control.ErrCSMSRefused, stationID)
	default:
		return found, nil
	}
}

// connectedPath returns the path of the state that says if a station is
// connected.
func connectedPath(device string) string {
	return "/get/" + url.PathEscape(device+".connected")
}

// notThere returns the error for a station that ioBroker does not have.
func (t *Target) notThere(stationID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.registered[stationID] {
		return fmt.Errorf("%w: the station %q has not connected yet",
			control.ErrCSMSRefused, stationID)
	}

	return fmt.Errorf("%w: %q", control.ErrUnknownStation, stationID)
}

// waitFor returns nil when ioBroker has the state, and errNoState when it does
// not have it in time.
func (t *Target) waitFor(ctx context.Context, id string) error {
	path := "/get/" + url.PathEscape(id)
	last := time.Now().Add(t.cfg.StateWait)

	for {
		err := t.get(ctx, path, new(state))
		if !errors.Is(err, errNoState) || !time.Now().Before(last) {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(pollInterval):
		}
	}
}

// get calls the API, and reads the answer into result.
func (t *Target) get(ctx context.Context, path string, result *state) error {
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, t.cfg.URL+path, http.NoBody)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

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

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return errNoState
	default:
		return fmt.Errorf("%w: HTTP %d: %s",
			control.ErrCSMSRefused, resp.StatusCode, answer)
	}

	err = json.Unmarshal(answer, result)
	if err != nil {
		return fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSRefused, err)
	}

	return nil
}
