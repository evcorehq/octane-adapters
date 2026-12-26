package evtivity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/evcorehq/octane-adapters/control"
)

// commandWait is how long SendCommand waits for an early refusal. EVtivity
// answers a command only when the station has answered it.
const commandWait = 2 * time.Second

// The keys of ChangeConfiguration.req that EVtivity sends only through an API
// of their own (OCPP 1.6 Security Whitepaper, section 3).
const (
	keyPassword        = "AuthorizationKey"
	keySecurityProfile = "SecurityProfile"
)

// apiRequest is a request of the REST API that makes EVtivity send a command.
type apiRequest struct {
	body   any
	method string
	path   string
}

// SendCommand asks EVtivity to send the action to the station. A station that
// is not connected is an error.
//
// EVtivity changes the password and the security profile of a station only
// through the API of the station, so that it knows the new value too. After a
// new security profile it sends a Reset by itself.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	row, err := t.findStation(ctx, stationID)
	if err != nil {
		return err
	}

	request, err := commandRequest(row, action, payload)
	if err != nil {
		return err
	}

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error { return t.command(ctx, request) },
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// commandRequest returns the request that sends the action.
func commandRequest(
	row station,
	action string,
	payload json.RawMessage,
) (apiRequest, error) {
	if row.OCPPProtocol == protocol16 && action == "ChangeConfiguration" {
		request, special, err := securityRequest(row, payload)
		if special || err != nil {
			return request, err
		}
	}

	body := map[string]json.RawMessage{}

	err := json.Unmarshal(payload, &body)
	if err != nil {
		return apiRequest{}, fmt.Errorf("decode the payload: %w", err)
	}

	//nolint:errchkjson // a string always has a JSON form
	body["stationId"], _ = json.Marshal(row.StationID)

	version := "v21"
	if row.OCPPProtocol == protocol16 {
		version = "v16"
	}

	return apiRequest{
		body: body, method: http.MethodPost,
		path: "/v1/ocpp/commands/" + version + "/" + url.PathEscape(action),
	}, nil
}

// securityRequest returns the request that changes the password or the
// security profile. It reports false for each other key.
func securityRequest(
	row station,
	payload json.RawMessage,
) (apiRequest, bool, error) {
	var change struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	err := json.Unmarshal(payload, &change)
	if err != nil {
		return apiRequest{}, false, fmt.Errorf("decode the payload: %w", err)
	}

	request := apiRequest{body: nil, method: "", path: stationPath(row)}

	switch change.Key {
	case keyPassword:
		request.method = http.MethodPost
		request.path += "/credentials"
		request.body, err = passwordBody(change.Value)
	case keySecurityProfile:
		request.method = http.MethodPatch
		request.body, err = profileBody(change.Value)
	default:
		return request, false, nil
	}

	if err != nil {
		return apiRequest{}, false, err
	}

	// EVtivity only stores the value when the station is not connected.
	if !row.IsOnline {
		return apiRequest{}, false, errNotConnected()
	}

	return request, true, nil
}

func passwordBody(value string) (any, error) {
	text, err := passwordText(value)
	if err != nil {
		return nil, err
	}

	return map[string]string{"password": text}, nil
}

func profileBody(value string) (any, error) {
	profile, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("%w: security profile %q",
			control.ErrNotSupported, value)
	}

	return map[string]int{"securityProfile": profile}, nil
}

func errNotConnected() error {
	return fmt.Errorf("%w: the station is not connected",
		control.ErrCSMSRefused)
}

// command sends a command. EVtivity answers 202 when the station is not
// connected.
func (t *Target) command(ctx context.Context, request apiRequest) error {
	status, err := t.call(
		ctx, request.method, request.path, request.body, nil)
	if err != nil {
		return err
	}

	if status == http.StatusAccepted {
		return errNotConnected()
	}

	return nil
}
