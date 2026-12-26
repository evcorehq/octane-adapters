package evtivity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/evcorehq/octane-adapters/control"
)

// commandWait is how long SendCommand waits for an early refusal. EVtivity
// answers a command only when the station has answered it.
const commandWait = 2 * time.Second

// The configuration keys that EVtivity sends only through an API of their own.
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
	request, special, err := securityRequest(row, action, payload)
	if special || err != nil {
		return request, err
	}

	body := map[string]json.RawMessage{}

	err = decode(payload, &body)
	if err != nil {
		return apiRequest{}, err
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
// security profile. It reports false for each other command.
func securityRequest(
	row station,
	action string,
	payload json.RawMessage,
) (apiRequest, bool, error) {
	var (
		request apiRequest
		err     error
	)

	switch action {
	case "ChangeConfiguration":
		request, err = keyRequest(row, payload)
	case "SetVariables":
		request, err = variableRequest(row, payload)
	default:
	}

	if err != nil || request.path == "" {
		return apiRequest{}, false, err
	}

	// EVtivity only stores the value when the station is not connected.
	if !row.IsOnline {
		return apiRequest{}, false, errNotConnected()
	}

	return request, true, nil
}

// keyRequest returns the request for a key of OCPP 1.6, or one without a path.
func keyRequest(
	row station,
	payload json.RawMessage,
) (apiRequest, error) {
	var change struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	err := decode(payload, &change)
	if err != nil {
		return apiRequest{}, err
	}

	switch change.Key {
	case keyPassword:
		text, err := passwordText(change.Value)
		if err != nil {
			return apiRequest{}, err
		}

		return passwordRequest(row, text), nil
	case keySecurityProfile:
		profile, err := strconv.Atoi(change.Value)
		if err != nil {
			return apiRequest{}, fmt.Errorf("%w: security profile %q",
				control.ErrNotSupported, change.Value)
		}

		return apiRequest{
			body:   map[string]int{"securityProfile": profile},
			method: http.MethodPatch, path: stationPath(row),
		}, nil
	default:
		return apiRequest{body: nil, method: "", path: ""}, nil
	}
}

// variableRequest returns the request for the password variable of OCPP 2.x,
// or one without a path. A request with more variables stays a command.
func variableRequest(
	row station,
	payload json.RawMessage,
) (apiRequest, error) {
	type name struct {
		Name string `json:"name"`
	}

	type variable struct {
		Component name   `json:"component"`
		Variable  name   `json:"variable"`
		Value     string `json:"attributeValue"`
	}

	var change struct {
		Data []variable `json:"setVariableData"`
	}

	err := decode(payload, &change)
	if err != nil {
		return apiRequest{}, err
	}

	for _, first := range change.Data {
		password := variable{
			Component: name{Name: "SecurityCtrlr"},
			Variable:  name{Name: "BasicAuthPassword"}, Value: first.Value,
		}

		if slices.Equal(change.Data, []variable{password}) {
			return passwordRequest(row, first.Value), nil
		}
	}

	return apiRequest{body: nil, method: "", path: ""}, nil
}

func passwordRequest(row station, password string) apiRequest {
	return apiRequest{
		body:   map[string]string{"password": password},
		method: http.MethodPost, path: stationPath(row) + "/credentials",
	}
}

func decode(payload json.RawMessage, into any) error {
	err := json.Unmarshal(payload, into)
	if err != nil {
		return fmt.Errorf("decode the payload: %w", err)
	}

	return nil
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
