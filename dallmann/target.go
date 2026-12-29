package dallmann

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/evcorehq/octaneadapters/control"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("dallmann: invalid configuration")

// Config is the configuration of a [Target]. Each field is required.
type Config struct {
	// HTTPClient sends the requests.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned.
	CommandDone func(stationID, action string, err error)
	// ServerURL is the address of OCPP.Core.Server, such as
	// http://localhost:8081.
	ServerURL string
	// APIKey is ApiKey of OCPP.Core.Server.
	APIKey string
	// ManagementURL is the address of OCPP.Core.Management, such as
	// http://localhost:8082.
	ManagementURL string
	// User and Password sign in to the management. The user is an
	// administrator.
	User     string
	Password string
}

// Target does the operator steps of Octane in OCPP.Core. It is safe for
// concurrent use.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// browser keeps the session of the web pages, and api calls the server
	// API. Both follow no redirect: net/http would send the API key to the
	// other host too.
	browser *http.Client
	api     *http.Client
	cfg     Config
	// mu keeps one step at a time on the web pages, because they share a
	// session.
	mu sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	err := cfg.check()
	if err != nil {
		return nil, err
	}

	cfg.ServerURL = strings.TrimSuffix(cfg.ServerURL, slash)
	cfg.ManagementURL = strings.TrimSuffix(cfg.ManagementURL, slash)

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("dallmann: cookie jar: %w", err)
	}

	api := *cfg.HTTPClient
	api.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	browser := api
	browser.Jar = jar

	return &Target{
		Unsupported: control.Unsupported{}, browser: &browser, api: &api,
		cfg: cfg, mu: sync.Mutex{},
	}, nil
}

// check returns an error for a field without a usable value.
func (c Config) check() error {
	for _, address := range []string{c.ServerURL, c.ManagementURL} {
		base, err := url.Parse(address)
		if err != nil || base.Scheme == "" || base.Host == "" {
			return fmt.Errorf("%w: %q is not an absolute URL",
				ErrConfig, address)
		}
	}

	if c.HTTPClient == nil || c.CommandDone == nil || c.APIKey == "" ||
		c.User == "" || c.Password == "" {
		return fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	return nil
}

// stationForm is the form of a station.
func stationForm() form {
	return form{path: "/Home/ChargePoint/", idField: "ChargePointId"}
}

// slash separates the parts of a path. OCPP.Core takes no id that has one.
const slash = "/"

const (
	noSecurity = 0
	basicAuth  = 1
)

// RegisterStation makes the station known, with its password. It replaces the
// name, the comment and the number of connectors of a known station.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	fields, err := stationFields(stationID, station)
	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	err = again(func() error {
		return t.store(ctx, stationForm(), stationID, fields)
	})
	if err != nil {
		return fmt.Errorf("store the station: %w", err)
	}

	return nil
}

// stationFields are the fields of the form of a station. An empty user name
// makes OCPP.Core forget the password.
func stationFields(
	stationID string,
	station control.Station,
) (url.Values, error) {
	err := checkRow(stationID)
	if err != nil {
		return nil, err
	}

	if station.SerialNumber != "" || station.OrganizationName != "" {
		return nil, fmt.Errorf("%w: OCPP.Core knows a client certificate by "+
			"its thumbprint only", control.ErrNotSupported)
	}

	fields := url.Values{
		"Name": {stationID}, "MaxConnectorId": {"10"}, "Comment": {""},
		"Username": {""}, "Password": {""}, "ClientCertThumb": {""},
	}

	switch {
	case station.SecurityProfile == noSecurity &&
		station.BasicAuthPassword == nil:
		return fields, nil
	case station.SecurityProfile > basicAuth ||
		station.BasicAuthPassword == nil:
		return nil, fmt.Errorf("%w: OCPP.Core stores no security profile, "+
			"only a password", control.ErrNotSupported)
	default:
	}

	password, err := passwordText(station)
	if err != nil {
		return nil, err
	}

	fields.Set("Username", stationID)
	fields.Set("Password", password)

	return fields, nil
}

// storable matches a password that the form of a station takes.
var storable = regexp.MustCompile(`^[!-~]{1,50}$`)

// passwordText gives the text of the password. The contract holds an OCPP 1.6
// one in hexadecimal digits.
func passwordText(station control.Station) (string, error) {
	text := *station.BasicAuthPassword

	if station.OCPPVersion == control.Version16 {
		content, err := hex.DecodeString(text)
		if err != nil {
			return "", fmt.Errorf("%w: the password is not hexadecimal",
				control.ErrNotSupported)
		}

		text = string(content)
	}

	if !storable.MatchString(text) {
		return "", fmt.Errorf("%w: OCPP.Core stores a password as text of 1 "+
			"to 50 characters", control.ErrNotSupported)
	}

	return text, nil
}
