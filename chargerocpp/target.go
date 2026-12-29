package chargerocpp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	// accepted, blocked and invalid are the statuses that the CSMS gives an
	// id token. It gives a station only accepted.
	accepted = "Accepted"
	blocked  = "Blocked"
	invalid  = "Invalid"
	// cardsPath lists the RFID cards, and uploadPath adds some.
	cardsPath  = "/api/rfids"
	uploadPath = "/api/rfid-upload"
	// cardPath and commandPath are the paths of one card and of the commands.
	cardPath    = "/api/rfid/"
	commandPath = "/api/command/"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("chargerocpp: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned. Required.
	CommandDone func(stationID, action string, err error)
	// URL is the address of Charger-OCPP. Required.
	URL string
}

// Target does the operator steps of Octane through the API of Charger-OCPP.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// registered holds the ids of the stations of RegisterStation. The CSMS
	// does not know a station before it connects.
	registered map[string]bool
	cfg        Config
	mu         sync.Mutex
	// cards lets one call at a time change the cards. The CSMS does not
	// refuse a second card with the same id token.
	cards sync.Mutex
}

var _ control.Target = (*Target)(nil)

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
		cards: sync.Mutex{},
	}, nil
}

// RegisterStation returns nil for a station that the CSMS takes, which is each
// one of OCPP 1.6 without security.
func (t *Target) RegisterStation(
	_ context.Context,
	stationID string,
	station control.Station,
) error {
	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: the CSMS has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	}

	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" || station.OrganizationName != "" {
		return fmt.Errorf("%w: the CSMS does not check who a station is",
			control.ErrNotSupported)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.registered[stationID] = true

	return nil
}

// SetBootNotification returns nil for the status Accepted, the only one that
// the CSMS answers with.
func (*Target) SetBootNotification(
	_ context.Context,
	_ string,
	answer control.BootNotification,
) error {
	if answer.Status.String() != accepted || answer.Interval != nil {
		return fmt.Errorf("%w: the CSMS accepts each station, with one "+
			"heartbeat interval for all", control.ErrNotSupported)
	}

	return nil
}

// ProvisionIDToken stores the id token as an RFID card, or deletes its card for
// the status Invalid.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	err := checkToken(token)
	if err != nil {
		return err
	}

	t.cards.Lock()
	defer t.cards.Unlock()

	found, err := t.cardsOf(ctx, idToken)
	if err != nil {
		return err
	}

	if token.Status == invalid {
		return t.deleteCards(ctx, found)
	}

	if found == nil {
		found, err = t.addCard(ctx, idToken)
		if err != nil {
			return err
		}
	}

	return t.setStatus(ctx, found, token.Status)
}

// checkToken refuses what the CSMS cannot store.
func checkToken(token control.IDToken) error {
	switch token.Status {
	case accepted, blocked, invalid:
	default:
		return fmt.Errorf("%w: the CSMS does not answer %s for an id token",
			control.ErrNotSupported, token.Status)
	}

	if token.ExpiryDate != nil || token.Type != "" ||
		token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: the CSMS stores only if an id token is blocked",
			control.ErrNotSupported)
	}

	return nil
}

// SendCommand asks the CSMS to send the action to the station.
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

	path := commandPath + url.PathEscape(stationID) + "/" + name

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error {
			return t.send(ctx, http.MethodPost, path, body, nil)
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
