package citrineos

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/evcorehq/octaneadapters/control"
)

// ErrConfig means a [Config] field is missing or wrong.
var ErrConfig = errors.New("citrineos: invalid config")

const (
	// idTokenType is the CitrineOS id token type of an OCPP 1.6 id token,
	// which has no type; Central is the default of the CitrineOS
	// operator UI.
	idTokenType = "Central"
	// adminRole is the CitrineOS role of the REST token.
	adminRole = "admin"
	// minTenantID is the lowest CitrineOS tenant id.
	minTenantID = 1
	// invalidStatus is the status of a group that no operator provisioned.
	invalidStatus = "Invalid"
	// noID is the id of a row that does not exist.
	noID = 0
	// noStatus is the HTTP status of a request that got no answer.
	noStatus = 0
)

// Column and variable names of the GraphQL requests.
const (
	fieldTenantID  = "tenantId"
	fieldStatus    = "status"
	fieldConnName  = "ocppConnectionName"
	fieldCreatedAt = "createdAt"
	fieldUpdatedAt = "updatedAt"
	fieldProtocol  = "protocol"
	// fieldSetOnCharger says that the station has the value already.
	fieldSetOnCharger = "setOnCharger"
	varID             = "id"
	varName           = "name"
	varObject         = "object"
	// columnPrepaid and columnBalance are the credit of a token.
	columnPrepaid = "isPrepaid"
	columnBalance = "prepaidBalance"

	columnTokenType = "idTokenType"
	varIDToken      = "idToken"
	varTenant       = "tenant"

	// noProfile is the security profile of a station without security.
	noProfile = 0
)

// Config is the configuration of a [Target].
type Config struct {
	// HTTPClient sends the requests. nil means [http.DefaultClient].
	HTTPClient *http.Client
	// Now returns the current time, for the createdAt and updatedAt
	// columns. nil means [time.Now].
	Now func() time.Time
	// APIURL is the base URL of the CitrineOS REST API, for example
	// http://citrine:8080.
	APIURL string
	// GraphQLURL is the URL of the CitrineOS GraphQL API, for example
	// http://graphql-engine:8080/v1/graphql.
	GraphQLURL string
	// GraphQLAdminSecret is sent as the x-hasura-admin-secret header when
	// it is not empty.
	GraphQLAdminSecret string
	// TenantID is the CitrineOS tenant of the stations and tokens.
	// CitrineOS's default tenant is 1.
	TenantID int
}

// Target implements [control.Target] for CitrineOS v2.1.0.
type Target struct {
	// The operations of OCPP 2.1 that CitrineOS v2.1.0 has no API for.
	control.Unsupported

	client *http.Client
	now    func() time.Time
	cfg    Config

	mu    sync.Mutex
	token string
	// versions holds the OCPP version of each station that speaks another
	// one than OCPP 1.6.
	versions map[string]string
	// registering holds a lock for each station, so that the version here is
	// the one that CitrineOS stored last.
	registering map[string]*sync.Mutex
	// last is the id token that was provisioned last.
	last string
}

var _ control.Target = (*Target)(nil)

// New returns a [Target] for cfg.
func New(cfg Config) (*Target, error) {
	err := checkURL("APIURL", cfg.APIURL)
	if err == nil {
		err = checkURL("GraphQLURL", cfg.GraphQLURL)
	}

	if err != nil {
		return nil, err
	}

	if cfg.TenantID < minTenantID {
		return nil, fmt.Errorf("%w: TenantID %d must be at least %d",
			ErrConfig, cfg.TenantID, minTenantID)
	}

	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	now := cfg.Now
	if now == nil {
		now = time.Now
	}

	return &Target{
		Unsupported: control.Unsupported{},
		client:      client,
		now:         now,
		cfg:         cfg,
		mu:          sync.Mutex{},
		token:       "",
		versions:    map[string]string{},
		registering: map[string]*sync.Mutex{},
		last:        "",
	}, nil
}

func checkURL(name, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("%w: %s %q is not an absolute URL",
			ErrConfig, name, raw)
	}

	return nil
}

// protocol is the CitrineOS protocol of an OCPP version.
func protocol(version string) string {
	return "ocpp" + version
}

// RegisterStation creates the charging station in CitrineOS, or sets the
// protocol of one that exists when its OCPP version is another one. When
// station sets a basic-auth password, it stores the
// password with POST /commands/setStationPassword, with setOnCharger set:
// the password is stored for the station's authentication and nothing is
// sent to the station. A station with a security profile also gets a
// connector, because CitrineOS creates one by itself only for a station
// without security.
//
// CitrineOS keeps no security profile for each station: the port that the
// station connects to sets it. So the profile needs no request. In profile 3
// it compares the commonName of the client certificate with the
// chargePointSerialNumber of the station, so RegisterStation stores the
// serial number. It does not check the organizationName there. It does check
// it in the certificate request of an OCPP 2.x station, against the variable
// OrganizationName of the station, so RegisterStation stores that too.
func (t *Target) RegisterStation(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	err := t.storeVersion(ctx, stationID, station.OCPPVersion)
	if err != nil {
		return err
	}

	if station.SecurityProfile != noProfile {
		err = t.ensureConnector(ctx, stationID)
		if err != nil {
			return err
		}
	}

	err = t.setCertificateNames(ctx, stationID, station)
	if err != nil {
		return err
	}

	if station.BasicAuthPassword == nil {
		return nil
	}

	password, err := passwordText(
		station.OCPPVersion, *station.BasicAuthPassword)
	if err != nil {
		return err
	}

	return t.setPassword(ctx, stationID, password)
}

// passwordText returns the text of a password. In OCPP 2.x that is the
// password itself. In OCPP 1.6 password holds it in hexadecimal form, as
// AuthorizationKey does (Security Whitepaper section 2.3). CitrineOS stores
// the password as text and compares it with the
// text of the Authorization header, so it cannot hold a password whose
// bytes are not printable ASCII: that gets [control.ErrNotSupported].
func passwordText(version, password string) (string, error) {
	if version != control.Version16 {
		return password, nil
	}

	decoded, err := hex.DecodeString(password)
	if err != nil {
		return "", fmt.Errorf("%w: a password that is not hexadecimal",
			control.ErrNotSupported)
	}

	for _, char := range decoded {
		if char <= ' ' || char > '~' {
			return "", fmt.Errorf("%w: a password of binary data",
				control.ErrNotSupported)
		}
	}

	return string(decoded), nil
}

// SetBootNotification sets the boot configuration of the station, which
// CitrineOS uses to answer its BootNotification. The interval sets both the
// time between two heartbeats and the time that a station waits before it
// tries again. CitrineOS asks an OCPP 2.0.1 station that it answers with
// Pending for a report by itself. That stays on: without it CitrineOS answers
// Accepted, because it has nothing left to do before the station may start.
func (t *Target) SetBootNotification(
	ctx context.Context,
	stationID string,
	answer control.BootNotification,
) error {
	body := map[string]any{fieldStatus: answer.Status.String()}
	if answer.Interval != nil {
		body["heartbeatInterval"] = *answer.Interval
		body["bootRetryInterval"] = *answer.Interval
	}

	query := url.Values{}
	query.Set(fieldTenantID, strconv.Itoa(t.cfg.TenantID))
	query.Set(fieldConnName, stationID)

	const path = "/commands/bootConfig"

	status, answerBody, err := t.rest(ctx, http.MethodPut, path, query, body)
	if err != nil {
		return err
	}

	if status == http.StatusNotFound {
		return fmt.Errorf("%w: %s: %s",
			control.ErrUnknownStation, stationID, answerBody)
	}

	return checkStatus(http.MethodPut, path, status, answerBody)
}

// ProvisionIDToken stores the id token as a CitrineOS authorization:
// status, type, cacheExpiryDateTime from the expiry date, and
// groupAuthorizationId from the group. CitrineOS keeps a group as a token too.
// A group that no operator provisioned gets the status Invalid, so its id opens
// no transaction.
func (t *Target) ProvisionIDToken(
	ctx context.Context,
	idToken string,
	token control.IDToken,
) error {
	set, err := t.authorizationColumns(ctx, token)
	if err != nil {
		return err
	}

	rowID, err := t.authorizationRowID(ctx, idToken)
	if err != nil {
		return err
	}

	if rowID != noID {
		err = t.graphQL(ctx, updateAuthorization,
			map[string]any{varID: rowID, varObject: set}, nil)
	} else {
		err = t.insertAuthorization(ctx, idToken, set)
	}

	if err != nil {
		return err
	}

	t.mu.Lock()
	t.last = idToken
	t.mu.Unlock()

	return nil
}

// SendCommand asks CitrineOS to send the action to the station through
// its REST endpoint for the OCPP version that the station was registered
// with. After a new password that the station accepts, it stores the password
// for the next connection.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	version := t.version(stationID)

	module, ok := commandModule(version, action)
	if !ok {
		return fmt.Errorf("%w: CitrineOS v2.1.0 has no OCPP %s endpoint "+
			"for %s", control.ErrNotSupported, version, action)
	}

	path := "/ocpp/" + version + "/" + module + "/" + lowerFirst(action)
	query := url.Values{}
	query.Set("identifier", stationID)
	query.Set(fieldTenantID, strconv.Itoa(t.cfg.TenantID))

	status, answer, err := t.rest(ctx, http.MethodPost, path, query, payload)
	if err != nil {
		return err
	}

	err = checkStatus(http.MethodPost, path, status, answer)
	if err != nil {
		return err
	}

	err = checkConfirmations(path, answer)
	if err == nil {
		t.keepPassword(ctx, stationID, action, payload)

		return nil
	}

	// CitrineOS gives the same answer for a station that it does not know and
	// for one that is not connected.
	rowID, lookupErr := t.stationRowID(ctx, stationID)
	if lookupErr == nil && rowID == noID {
		return fmt.Errorf("%w: %s", control.ErrUnknownStation, stationID)
	}

	return err
}

// storeVersion stores the station with its OCPP version in CitrineOS, and
// remembers the version. It does so for one registration of a station at a
// time.
func (t *Target) storeVersion(
	ctx context.Context,
	stationID, version string,
) error {
	lock := t.registration(stationID)

	lock.Lock()
	defer lock.Unlock()

	err := t.ensureStation(ctx, stationID, version)
	if err != nil {
		return err
	}

	t.setVersion(stationID, version)

	return nil
}

// registration returns the lock for the registrations of the station.
func (t *Target) registration(stationID string) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()

	lock, known := t.registering[stationID]
	if !known {
		lock = new(sync.Mutex)
		t.registering[stationID] = lock
	}

	return lock
}

// setVersion remembers the OCPP version of the station.
func (t *Target) setVersion(stationID, version string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.versions[stationID] = version
}

// version returns the OCPP version that the station was registered with.
func (t *Target) version(stationID string) string {
	t.mu.Lock()
	defer t.mu.Unlock()

	version, ok := t.versions[stationID]
	if !ok {
		return control.Version16
	}

	return version
}

// registeredAs reports whether this Target registered the station with version.
func (t *Target) registeredAs(stationID, version string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.versions[stationID] == version
}

// authorizationColumns returns the columns that provisioning sets on an
// existing authorization.
func (t *Target) authorizationColumns(
	ctx context.Context,
	token control.IDToken,
) (map[string]any, error) {
	account, err := readAccount(token.Account)
	if err != nil {
		return nil, err
	}

	set := map[string]any{
		fieldStatus:            token.Status,
		"cacheExpiryDateTime":  nil,
		"groupAuthorizationId": nil,
		// A story can leave a transaction open.
		"concurrentTransaction": true,
		columnPrepaid:           account.Balance != nil,
		columnBalance:           account.Balance,
		columnTokenType:         cmp.Or(token.Type, idTokenType),
		fieldUpdatedAt:          t.timestamp(),
	}

	if token.ExpiryDate != nil {
		set["cacheExpiryDateTime"] = token.ExpiryDate.String()
	}

	if token.GroupID == "" {
		return set, nil
	}

	groupID, err := t.groupRowID(ctx, token.GroupID)
	if err != nil {
		return nil, err
	}

	set["groupAuthorizationId"] = groupID

	return set, nil
}

// account is what CitrineOS can keep about the driver of a token.
type account struct {
	// Balance is the credit of a prepaid card, in the currency.
	Balance *json.Number `json:"balance"`
	// EnergyTransfer are the energy transfer modes that the driver may use.
	EnergyTransfer []string `json:"energyTransfer"`
}

// readAccount returns the account of a token. CitrineOS sends a driver no
// tariff, and has no list of allowed energy transfer modes: it allows each one.
// So only a list that has a mode of bidirectional charging is true for it.
func readAccount(data json.RawMessage) (account, error) {
	var read account

	if data == nil {
		return read, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&read)
	if err != nil {
		return account{}, fmt.Errorf("%w: CitrineOS cannot store the account "+
			"%s: %w", control.ErrNotSupported, data, err)
	}

	bidirectional := func(mode string) bool {
		return strings.HasSuffix(mode, "_BPT")
	}

	if read.EnergyTransfer != nil &&
		!slices.ContainsFunc(read.EnergyTransfer, bidirectional) {
		return account{}, fmt.Errorf("%w: CitrineOS allows a driver each "+
			"energy transfer mode", control.ErrNotSupported)
	}

	return read, nil
}

// lastToken returns the id token that was provisioned last, or "".
func (t *Target) lastToken() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.last
}

// insertAuthorization adds the authorization of idToken, with the columns of
// set.
func (t *Target) insertAuthorization(
	ctx context.Context,
	idToken string,
	set map[string]any,
) error {
	set[varIDToken] = idToken
	if set[columnPrepaid] == nil {
		set[columnPrepaid] = false
	}

	set[fieldTenantID] = t.cfg.TenantID
	set[fieldCreatedAt] = set[fieldUpdatedAt]

	return t.graphQL(ctx, insertAuthorization,
		map[string]any{varObject: set}, nil)
}

// groupRowID returns the CitrineOS id of the authorization of a group, and adds
// it when there is none.
func (t *Target) groupRowID(
	ctx context.Context,
	groupID string,
) (int, error) {
	rowID, err := t.authorizationRowID(ctx, groupID)
	if err != nil || rowID != noID {
		return rowID, err
	}

	err = t.insertAuthorization(ctx, groupID, map[string]any{
		fieldStatus:     invalidStatus,
		columnTokenType: idTokenType,
		fieldUpdatedAt:  t.timestamp(),
	})
	if err != nil {
		return noID, err
	}

	return t.authorizationRowID(ctx, groupID)
}

// ensureStation inserts the station unless CitrineOS knows it. It sets the
// protocol of a known one, unless this Target has set the same one before.
func (t *Target) ensureStation(
	ctx context.Context,
	stationID, version string,
) error {
	rowID, err := t.stationRowID(ctx, stationID)
	if err != nil {
		return err
	}

	now := t.timestamp()

	if rowID != noID {
		if t.registeredAs(stationID, version) {
			return nil
		}

		return t.graphQL(ctx, updateStation, map[string]any{
			varID: rowID,
			varObject: map[string]any{
				fieldProtocol: protocol(version), fieldUpdatedAt: now,
			},
		}, nil)
	}

	object := map[string]any{
		fieldConnName:              stationID,
		"isOnline":                 false,
		fieldProtocol:              protocol(version),
		"use16StatusNotification0": true,
		fieldTenantID:              t.cfg.TenantID,
		fieldCreatedAt:             now,
		fieldUpdatedAt:             now,
	}

	return t.graphQL(ctx, insertStation, map[string]any{varObject: object}, nil)
}

// setSerialNumber stores the serial number of a station that CitrineOS knows.
func (t *Target) setSerialNumber(
	ctx context.Context,
	stationID string,
	serialNumber string,
) error {
	rowID, err := t.stationRowID(ctx, stationID)
	if err != nil {
		return err
	}

	return t.graphQL(ctx, updateStation, map[string]any{
		varID: rowID,
		varObject: map[string]any{
			"chargePointSerialNumber": serialNumber,
			fieldUpdatedAt:            t.timestamp(),
		},
	}, nil)
}

// setCertificateNames stores what the client certificate of the station names.
func (t *Target) setCertificateNames(
	ctx context.Context,
	stationID string,
	station control.Station,
) error {
	if station.SerialNumber != "" {
		err := t.setSerialNumber(ctx, stationID, station.SerialNumber)
		if err != nil {
			return err
		}
	}

	if station.OrganizationName == "" ||
		station.OCPPVersion == control.Version16 {
		return nil
	}

	// The CSMS compares it with the certificate request of the station.
	return t.setVariable(ctx, stationID,
		"SecurityCtrlr", "OrganizationName", station.OrganizationName)
}

// setPassword stores the station's basic-auth password in CitrineOS.
func (t *Target) setPassword(
	ctx context.Context,
	stationID, password string,
) error {
	query := url.Values{}
	query.Set(fieldTenantID, strconv.Itoa(t.cfg.TenantID))

	return t.confirmed(ctx, http.MethodPost, "/commands/setStationPassword",
		query, map[string]any{
			fieldConnName:     stationID,
			"password":        password,
			fieldSetOnCharger: true,
		})
}

// setVariable stores a variable of the station, as if the station had reported
// it.
func (t *Target) setVariable(
	ctx context.Context,
	stationID, component, variable, value string,
) error {
	query := url.Values{}
	query.Set(fieldTenantID, strconv.Itoa(t.cfg.TenantID))
	query.Set(fieldConnName, stationID)
	query.Set(fieldSetOnCharger, "true")

	return t.confirmed(ctx, http.MethodPut,
		"/commands/provisionStationVariables", query, map[string]any{
			"component":         map[string]any{varName: component},
			"variable":          map[string]any{varName: variable},
			"variableAttribute": []any{map[string]any{"value": value}},
		})
}

// confirmed sends a REST request whose answer is one confirmation, and fails
// unless that is a success.
func (t *Target) confirmed(
	ctx context.Context,
	method, path string,
	query url.Values,
	body any,
) error {
	status, answer, err := t.rest(ctx, method, path, query, body)
	if err != nil {
		return err
	}

	err = checkStatus(method, path, status, answer)
	if err != nil {
		return err
	}

	var result confirmation

	if json.Unmarshal(answer, &result) != nil || !result.Success {
		return fmt.Errorf("%w: %s %s: %s",
			control.ErrCSMSRefused, method, path, answer)
	}

	return nil
}

// confirmation is one item of the answer of a CitrineOS message
// endpoint.
type confirmation struct {
	Payload any  `json:"payload"`
	Success bool `json:"success"`
}

// checkConfirmations fails unless answer has a confirmation, and every one is a
// success.
func checkConfirmations(path string, answer []byte) error {
	var confirmations []confirmation

	err := json.Unmarshal(answer, &confirmations)
	if err != nil {
		return fmt.Errorf("%w: POST %s: unreadable answer: %w",
			control.ErrCSMSRefused, path, err)
	}

	refused := func(item confirmation) bool { return !item.Success }

	if len(confirmations) == notSet ||
		slices.ContainsFunc(confirmations, refused) {
		return fmt.Errorf("%w: POST %s: %s",
			control.ErrCSMSRefused, path, answer)
	}

	return nil
}

// checkStatus fails unless status is a 2xx status.
func checkStatus(method, path string, status int, answer []byte) error {
	if status >= http.StatusOK && status < http.StatusMultipleChoices {
		return nil
	}

	return fmt.Errorf("%w: %s %s: HTTP %d: %s",
		control.ErrCSMSRefused, method, path, status, answer)
}

func (t *Target) timestamp() string {
	return t.now().UTC().Format(time.RFC3339Nano)
}

func lowerFirst(text string) string {
	first, size := utf8.DecodeRuneInString(text)

	return string(unicode.ToLower(first)) + text[size:]
}

// rest sends a REST request with the bearer token. It gets a new token
// once when CitrineOS answers 401.
func (t *Target) rest(
	ctx context.Context,
	method, path string,
	query url.Values,
	body any,
) (int, []byte, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return noStatus, nil, fmt.Errorf("citrineos: encode body: %w", err)
	}

	target := t.cfg.APIURL + path + "?" + query.Encode()

	status, answer, err := t.restOnce(
		ctx,
		method,
		target,
		encoded,
		t.cachedToken,
	)
	if err != nil || status != http.StatusUnauthorized {
		return status, answer, err
	}

	return t.restOnce(ctx, method, target, encoded, t.newToken)
}

func (t *Target) restOnce(
	ctx context.Context,
	method, target string,
	body []byte,
	token func(context.Context) (string, error),
) (int, []byte, error) {
	bearer, err := token(ctx)
	if err != nil {
		return noStatus, nil, err
	}

	return t.do(ctx, method, target, body,
		map[string]string{"Authorization": "Bearer " + bearer})
}

// cachedToken returns the cached REST token, or a new one when there is
// none.
func (t *Target) cachedToken(ctx context.Context) (string, error) {
	t.mu.Lock()
	token := t.token
	t.mu.Unlock()

	if token != "" {
		return token, nil
	}

	return t.newToken(ctx)
}

type tokenAnswer struct {
	AccessToken string `json:"accessToken"`
}

func decodeToken(answer []byte, token *tokenAnswer) bool {
	return json.Unmarshal(answer, token) == nil && token.AccessToken != ""
}

// newToken asks CitrineOS for a REST token with the admin role and
// caches it.
func (t *Target) newToken(ctx context.Context) (string, error) {
	body, err := json.Marshal(map[string]any{
		"roles":       []string{adminRole},
		fieldTenantID: t.cfg.TenantID,
	})
	if err != nil {
		return "", fmt.Errorf("citrineos: encode token request: %w", err)
	}

	const path = "/dev/token"

	status, answer, err := t.do(ctx, http.MethodPost, t.cfg.APIURL+path,
		body, nil)
	if err != nil {
		return "", err
	}

	var token tokenAnswer

	err = checkStatus(http.MethodPost, path, status, answer)
	if err == nil && !decodeToken(answer, &token) {
		err = fmt.Errorf("%w: POST %s: unreadable answer: %s",
			control.ErrCSMSRefused, path, answer)
	}

	if err != nil {
		return "", err
	}

	t.mu.Lock()
	t.token = token.AccessToken
	t.mu.Unlock()

	return token.AccessToken, nil
}

// do sends one HTTP request with a JSON body and returns the status and
// the answer body.
func (t *Target) do(
	ctx context.Context,
	method, target string,
	body []byte,
	headers map[string]string,
) (int, []byte, error) {
	req, err := http.NewRequestWithContext(
		ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return noStatus, nil, fmt.Errorf("citrineos: build request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	for name, value := range headers {
		req.Header.Set(name, value)
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return noStatus, nil, fmt.Errorf("%w: %s %s: %w",
			control.ErrCSMSUnavailable, method, req.URL.Path, err)
	}

	answer, err := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()

	err = errors.Join(err, closeErr)
	if err != nil {
		return noStatus, nil, fmt.Errorf("%w: %s %s: read answer: %w",
			control.ErrCSMSUnavailable, method, req.URL.Path, err)
	}

	return resp.StatusCode, answer, nil
}
