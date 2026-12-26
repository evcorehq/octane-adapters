package steve

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/evcorehq/octane-adapters/control"
)

// ErrConfig means that a [Config] is not valid.
var ErrConfig = errors.New("steve: invalid configuration")

// Config is the configuration of a [Target]. Each field is required.
type Config struct {
	// HTTPClient sends the requests.
	HTTPClient *http.Client
	// CommandDone gets the outcome of each command that was still running
	// when SendCommand returned.
	CommandDone func(stationID, action string, err error)
	// URL is the address of SteVe with its context path, such as
	// http://localhost:8180/steve.
	URL string
	// User and Password sign in to the web pages: auth.user and
	// auth.password of SteVe.
	User     string
	Password string
	// APIPassword is the password of User for the REST API: webapi.value of
	// SteVe.
	APIPassword string
}

// Target does the operator steps of Octane in SteVe. It is safe for
// concurrent use.
type Target struct {
	// Unsupported answers for each operation without a method below.
	control.Unsupported

	// browser keeps the session of the web pages, and follows no redirect.
	browser *http.Client
	cfg     Config
	// mu keeps one step at a time on the web pages, because they share a
	// session.
	mu sync.Mutex
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("%w: URL %q is not an absolute URL",
			ErrConfig, cfg.URL)
	}

	if cfg.HTTPClient == nil || cfg.CommandDone == nil || cfg.User == "" ||
		cfg.Password == "" || cfg.APIPassword == "" {
		return nil, fmt.Errorf("%w: a field has no value", ErrConfig)
	}

	cfg.URL = strings.TrimSuffix(cfg.URL, "/")

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("steve: cookie jar: %w", err)
	}

	browser := *cfg.HTTPClient
	browser.Jar = jar
	browser.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &Target{
		Unsupported: control.Unsupported{}, browser: &browser, cfg: cfg,
		mu: sync.Mutex{},
	}, nil
}

const stationsPage = "/manager/chargepoints"

// RegisterStation makes the station known and accepted, with its security
// profile and its password.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	info control.Station,
) error {
	fields, err := stationFields(stationID, info)
	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	key, err := t.findStation(ctx, stationID)

	switch {
	case errors.Is(err, control.ErrUnknownStation):
		fields.Set("add", "Add")

		err = t.submit(ctx, stationsPage+"/add",
			stationsPage+"/add/single", fields)
	case err == nil:
		fields.Set("update", "Update")
		fields.Set("chargeBoxPk", key)

		err = t.submit(ctx, stationsPage+"/details/"+key,
			stationsPage+"/update", fields)
	default:
		return err
	}

	if err != nil {
		return fmt.Errorf("store the station: %w", err)
	}

	return nil
}

// stationFields are the fields of the form of a station.
func stationFields(
	stationID string,
	info control.Station,
) (url.Values, error) {
	if info.OCPPVersion != control.Version16 {
		return nil, fmt.Errorf("%w: SteVe has no OCPP %s",
			control.ErrNotSupported, info.OCPPVersion)
	}

	if info.SerialNumber != "" || info.OrganizationName != "" {
		return nil, fmt.Errorf("%w: SteVe learns the serial number and the "+
			"CPO name from the station only", control.ErrNotSupported)
	}

	fields := url.Values{
		"chargeBoxId":        {stationID},
		"registrationStatus": {"ACCEPTED"},
		"securityProfile":    {"Profile_" + strconv.Itoa(info.SecurityProfile)},
		// The value of a checkbox that is not checked.
		"_insertConnectorStatusAfterTransactionMsg": {"on"},
		// SteVe refuses a form without an address.
		"address.city": {""},
	}

	if info.BasicAuthPassword != nil {
		password, err := passwordText(*info.BasicAuthPassword)
		if err != nil {
			return nil, err
		}

		fields.Set("authPassword", password)
	}

	return fields, nil
}

// printable matches text that a web form and a JSON body carry unchanged.
var printable = regexp.MustCompile(`^[!-~]+$`)

// passwordText gives the text of a password, which the contract and the key
// AuthorizationKey hold in hexadecimal form.
func passwordText(password string) (string, error) {
	text, err := hex.DecodeString(password)
	if err != nil || !printable.Match(text) {
		return "", fmt.Errorf("%w: SteVe stores a password as text",
			control.ErrNotSupported)
	}

	return string(text), nil
}

// allLinks puts no limit on the number of links.
const allLinks = -1

// stationLink matches the link to a station in the list of stations.
var stationLink = regexp.MustCompile(
	`details/(?P<key>\d+)">(?P<id>[^<]*)</a>`)

// findStation returns the primary key of the station. SteVe searches for a
// part of the id, and takes upper and lower case letters as the same.
func (t *Target) findStation(
	ctx context.Context,
	stationID string,
) (string, error) {
	query := url.Values{"chargeBoxId": {stationID}}

	text, err := t.page(ctx, stationsPage+"/query?"+query.Encode())
	if err != nil {
		return "", fmt.Errorf("find the station: %w", err)
	}

	key, id := stationLink.SubexpIndex("key"), stationLink.SubexpIndex("id")

	for _, link := range stationLink.FindAllStringSubmatch(text, allLinks) {
		if strings.EqualFold(html.UnescapeString(link[id]), stationID) {
			return link[key], nil
		}
	}

	return "", fmt.Errorf("%w: %s", control.ErrUnknownStation, stationID)
}
