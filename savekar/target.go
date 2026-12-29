package savekar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// noSecurity is the security profile of a station without one.
	noSecurity = 0
	// floatBits is the size of a number in JavaScript.
	floatBits = 64

	// everything is a page size that takes a whole list in one page.
	everything = "?limit=1000000"

	loginPath    = "/api/auth/login"
	sitesPath    = "/api/stations"
	chargersPath = "/api/chargers"
	tagsPath     = "/api/rfid"

	accepted = "Accepted"
	invalid  = "Invalid"
	rejected = "Rejected"

	// octane is the name of all that the adapter creates.
	octane = "Octane"
	// unknown fills the fields that the CSMS needs and Octane does not have.
	unknown = "unknown"
	// nothing fills the numbers that the CSMS needs.
	nothing = 0
	// someDay fills the date of manufacture.
	someDay = "2020-01-01T00:00:00Z"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("savekar: invalid configuration")

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. Required.
	HTTPClient *http.Client
	// URL is the address of the REST API of the CSMS. Required.
	URL string
	// Email is the address of the operator's account. Required.
	Email string
	// Password is the password of the operator's account. Required.
	Password string
}

// Target does the operator steps of Octane through the API of the CSMS.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	cfg Config
	// registering lets one call at a time look for the site and create it.
	registering sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL %q is not an absolute URL",
			ErrConfig, cfg.URL)
	}

	if cfg.HTTPClient == nil || cfg.Email == "" || cfg.Password == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	return &Target{
		Unsupported: control.Unsupported{},
		cfg:         cfg,
		registering: sync.Mutex{},
	}, nil
}

// RegisterStation makes the station known, if the CSMS does not have it.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	err := checkStation(stationID, station)
	if err != nil {
		return err
	}

	operator, err := t.login(ctx)
	if err != nil {
		return err
	}

	t.registering.Lock()
	defer t.registering.Unlock()

	_, err = operator.charger(ctx, stationID)
	if !errors.Is(err, control.ErrUnknownStation) {
		return err
	}

	site, err := operator.site(ctx)
	if err != nil {
		return err
	}

	err = operator.send(ctx, http.MethodPost, chargersPath, map[string]any{
		"name":                stationID,
		"serial_number":       stationID,
		"model":               octane,
		"manufacturer":        octane,
		"manufacturing_date":  someDay,
		"power_capacity":      nothing,
		"power_consumption":   nothing,
		"firmware_version":    unknown,
		"warranty_period":     unknown,
		"service_contacts":    unknown,
		"charging_station_id": site,
		ownerID:               operator.userID,
	}, nil)
	if err != nil {
		return fmt.Errorf("register the station: %w", err)
	}

	return nil
}

// checkStation refuses what the CSMS cannot store.
func checkStation(stationID string, station control.Station) error {
	if station.OCPPVersion != control.Version16 {
		return fmt.Errorf("%w: the CSMS has no OCPP %s",
			control.ErrNotSupported, station.OCPPVersion)
	}

	if station.SecurityProfile != noSecurity ||
		station.BasicAuthPassword != nil ||
		station.SerialNumber != "" ||
		station.OrganizationName != "" {
		return fmt.Errorf("%w: the CSMS does not check who a station is",
			control.ErrNotSupported)
	}

	_, err := strconv.ParseFloat(stationID, floatBits)
	if err == nil {
		return fmt.Errorf("%w: the CSMS takes the station id %s for its own "+
			"number of a charger", control.ErrNotSupported, stationID)
	}

	return nil
}

// checkToken refuses what the CSMS cannot store.
func checkToken(token control.IDToken) error {
	if token.Status != accepted && token.Status != invalid {
		return fmt.Errorf("%w: the CSMS does not answer %s for an id token",
			control.ErrNotSupported, token.Status)
	}

	if token.ExpiryDate != nil || token.Type != "" ||
		token.GroupID != "" || token.Account != nil {
		return fmt.Errorf("%w: the CSMS stores only if an id token is active",
			control.ErrNotSupported)
	}

	return nil
}

// ProvisionIDToken stores the id token as an RFID user, active or not.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	err := checkToken(token)
	if err != nil {
		return err
	}

	operator, err := t.login(ctx)
	if err != nil {
		return err
	}

	active := token.Status == accepted

	stored, err := operator.tag(ctx, idToken)
	if err != nil {
		return err
	}

	if stored != nil {
		err = operator.send(ctx, http.MethodPut,
			tagsPath+"/"+strconv.Itoa(stored.TagID),
			map[string]any{"active": active}, nil)
	} else {
		err = operator.send(ctx, http.MethodPost, tagsPath, map[string]any{
			"rfid_tag": idToken,
			"name":     octane,
			"active":   active,
			ownerID:    operator.userID,
		}, nil)
	}

	if err != nil {
		return fmt.Errorf("store the id token: %w", err)
	}

	return nil
}

// SendCommand asks the CSMS to send the action to the station. The CSMS answers
// when it has sent it.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	call, err := commandCall(action, payload)
	if err != nil {
		return err
	}

	operator, err := t.login(ctx)
	if err != nil {
		return err
	}

	call.body["chargerId"], err = operator.charger(ctx, stationID)
	if err != nil {
		return err
	}

	var sent struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}

	err = operator.send(ctx, http.MethodPost, call.path, call.body, &sent)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	// Most calls answer 200 for a station that is not connected.
	if sent.Status == rejected {
		return fmt.Errorf("%w: send %s: %s",
			control.ErrCSMSRefused, action, sent.Error)
	}

	return nil
}
