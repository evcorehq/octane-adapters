package dallmann

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

// commandWait is how long SendCommand waits for an early refusal. OCPP.Core
// answers a command only when the station has answered it.
const commandWait = 2 * time.Second

// The values that OCPP.Core sends each time.
const (
	softReset   = "Soft"
	idleReset   = "OnIdle"
	remoteType  = "ISO14443"
	connectorOf = 1
)

// The commands of the server API.
const (
	apiGetVariables = "GetVariables"
	apiSetVariables = "SetVariables"
	apiStart        = "StartTransaction"
)

// apiCall is a call of the server API: /API/{command}/{station}/{arguments}.
type apiCall struct {
	command   string
	arguments []string
	// variables is the body for a call about variables, or nil.
	variables *variables
}

// variables is the body of GetVariables and SetVariables of the server API.
type variables struct {
	ReportBase string     `json:"reportBase,omitempty"`
	Variables  []variable `json:"variables"`
}

type variable struct {
	Component     *component `json:"component,omitempty"`
	Value         *string    `json:"value,omitempty"`
	Variable      named      `json:"variable"`
	AttributeType string     `json:"attributeType,omitempty"`
}

// named is a variable of OCPP 2.x, or a configuration key of OCPP 1.6.
type named struct {
	Name     string `json:"name"`
	Instance string `json:"instance,omitempty"`
}

type component struct {
	EVSE     *evse  `json:"evse,omitempty"`
	Name     string `json:"name"`
	Instance string `json:"instance,omitempty"`
}

type evse struct {
	ConnectorID *int `json:"connectorId,omitempty"`
	ID          int  `json:"id"`
}

// SendCommand asks OCPP.Core to send the action to the station. A station that
// is not connected is an error.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	call, err := newCall(action, payload)
	if err != nil {
		return err
	}

	err = t.checkStation(ctx, stationID)
	if err != nil {
		return err
	}

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error { return t.call(ctx, stationID, call) },
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// checkStation returns an error for a station that OCPP.Core does not know. The
// server API has the same answer for that one as for a station that is not
// connected.
func (t *Target) checkStation(ctx context.Context, stationID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	page, err := t.find(ctx, stationForm(), stationID)
	if err != nil {
		return fmt.Errorf("find the station: %w", err)
	}

	if page == "" {
		return fmt.Errorf("%w: %s", control.ErrUnknownStation, stationID)
	}

	return nil
}

// call sends the call, and waits until the station has answered.
func (t *Target) call(
	ctx context.Context,
	stationID string,
	call apiCall,
) error {
	var path strings.Builder

	path.WriteString("/API/" + call.command + slash + url.PathEscape(stationID))

	for _, argument := range call.arguments {
		path.WriteString(slash + url.PathEscape(argument))
	}

	method, content := http.MethodGet, []byte(nil)

	if call.variables != nil {
		var err error

		method = http.MethodPost

		content, err = json.Marshal(call.variables)
		if err != nil {
			return fmt.Errorf("encode the request: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(
		ctx, method, t.cfg.ServerURL+path.String(), bytes.NewReader(content))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", t.cfg.APIKey)

	got, err := send(t.cfg.HTTPClient, req)
	if err != nil {
		return err
	}

	return call.result(path.String(), got)
}

// result returns an error when OCPP.Core did not send the request. It answers
// Rejected for a tag that is not Accepted, the same as for a station that
// rejects the request.
func (c apiCall) result(path string, got answer) error {
	var outcome struct {
		Status string `json:"status"`
	}

	switch {
	case got.status == http.StatusNotFound:
		return fmt.Errorf("%w: %s: the station is not connected",
			control.ErrCSMSRefused, path)
	case got.status != http.StatusOK:
		return fmt.Errorf("%w: %s: HTTP %d: %s",
			control.ErrCSMSRefused, path, got.status, got.body)
	case c.command != apiStart:
		return nil
	default:
	}

	err := json.Unmarshal([]byte(got.body), &outcome)
	if err != nil {
		return fmt.Errorf("%w: %s: decode the answer: %w",
			control.ErrCSMSRefused, path, err)
	}

	if outcome.Status == "Rejected" {
		return fmt.Errorf("%w: %s: %s", control.ErrCSMSRefused, path, got.body)
	}

	return nil
}

// newCall returns the call that sends the action with the payload.
func newCall(action string, payload json.RawMessage) (apiCall, error) {
	calls := map[string]func(json.RawMessage) (apiCall, error){
		"ChangeConfiguration":     changeConfiguration,
		"GetBaseReport":           getBaseReport,
		"GetConfiguration":        getConfiguration,
		"GetVariables":            getVariables,
		"RemoteStartTransaction":  remoteStart,
		"RequestStartTransaction": requestStart,
		"Reset":                   reset,
		"SetVariables":            setVariables,
		"UnlockConnector":         unlockConnector,
	}

	build, supported := calls[action]
	if !supported {
		return apiCall{}, fmt.Errorf("%w: OCPP.Core has no API that sends "+
			"this %s", control.ErrNotSupported, action)
	}

	return build(payload)
}

// decode reads the payload into members. A member that is not in members has no
// place in the API.
func decode(payload json.RawMessage, members any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(members)
	if err != nil {
		return fmt.Errorf("%w: OCPP.Core cannot send this payload: %w",
			control.ErrNotSupported, err)
	}

	return nil
}

// fixed says that OCPP.Core sends another value than the one of the payload.
func fixed(what string) error {
	return fmt.Errorf("%w: OCPP.Core sends only %s",
		control.ErrNotSupported, what)
}

func reset(payload json.RawMessage) (apiCall, error) {
	var members struct {
		Type string `json:"type"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	if members.Type != softReset && members.Type != idleReset {
		return apiCall{}, fixed("a Reset of the type " + softReset + " or " +
			idleReset)
	}

	return simple("Reset"), nil
}

// simple is a call without a body.
func simple(command string, arguments ...string) apiCall {
	return apiCall{command: command, arguments: arguments, variables: nil}
}

func unlockConnector(payload json.RawMessage) (apiCall, error) {
	var members struct {
		EVSEID      *int `json:"evseId"`
		ConnectorID int  `json:"connectorId"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	number := members.ConnectorID

	if members.EVSEID != nil {
		if members.ConnectorID != connectorOf {
			return apiCall{}, fixed("connector 1 of an EVSE")
		}

		number = *members.EVSEID
	}

	return simple("UnlockConnector", strconv.Itoa(number)), nil
}

func remoteStart(payload json.RawMessage) (apiCall, error) {
	var members struct {
		ConnectorID *int   `json:"connectorId"`
		IDTag       string `json:"idTag"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	return start(members.ConnectorID, members.IDTag)
}

// typedToken is an id token of OCPP 2.x.
type typedToken struct {
	IDToken string `json:"idToken"`
	Type    string `json:"type"`
}

func requestStart(payload json.RawMessage) (apiCall, error) {
	var members struct {
		EVSEID *int `json:"evseId"`
		// RemoteStartID is a number that OCPP.Core gives itself.
		RemoteStartID json.Number `json:"remoteStartId"`
		IDToken       typedToken  `json:"idToken"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	if members.IDToken.Type != remoteType {
		return apiCall{}, fixed("an id token of the type " + remoteType)
	}

	return start(members.EVSEID, members.IDToken.IDToken)
}

// start starts a transaction on a connector, or on an EVSE in OCPP 2.x.
func start(number *int, idToken string) (apiCall, error) {
	if number == nil {
		return apiCall{}, fixed("a start with a connector or an EVSE")
	}

	if idToken == "" || strings.Contains(idToken, slash) {
		return apiCall{}, fixed("an id token without a slash")
	}

	return simple(apiStart, strconv.Itoa(*number), idToken), nil
}

func getConfiguration(payload json.RawMessage) (apiCall, error) {
	var members struct {
		Key []string `json:"key"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	asked := make([]variable, len(members.Key))
	for index, key := range members.Key {
		asked[index] = keyVariable(key, nil)
	}

	return about(apiGetVariables, asked), nil
}

func changeConfiguration(payload json.RawMessage) (apiCall, error) {
	var members struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	return about(apiSetVariables,
		[]variable{keyVariable(members.Key, &members.Value)}), nil
}

// keyVariable is a configuration key of OCPP 1.6 as a variable.
func keyVariable(key string, value *string) variable {
	return variable{
		Component: nil, Variable: named{Name: key, Instance: ""},
		Value: value, AttributeType: "",
	}
}

// about is a call about variables.
func about(command string, content []variable) apiCall {
	return apiCall{
		command: command, arguments: nil,
		variables: &variables{Variables: content, ReportBase: ""},
	}
}

func getBaseReport(payload json.RawMessage) (apiCall, error) {
	var members struct {
		// RequestID is a number that OCPP.Core gives itself.
		RequestID  json.Number `json:"requestId"`
		ReportBase string      `json:"reportBase"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	call := about(apiGetVariables, []variable{})
	call.variables.ReportBase = members.ReportBase

	return call, nil
}

func getVariables(payload json.RawMessage) (apiCall, error) {
	var members struct {
		Data []variable `json:"getVariableData"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	for _, asked := range members.Data {
		if asked.Value != nil {
			return apiCall{}, fixed("GetVariables without a value")
		}
	}

	return about(apiGetVariables, members.Data), nil
}

// setVariable is one variable of SetVariables.
type setVariable struct {
	Component      *component `json:"component"`
	Variable       named      `json:"variable"`
	AttributeType  string     `json:"attributeType"`
	AttributeValue string     `json:"attributeValue"`
}

func setVariables(payload json.RawMessage) (apiCall, error) {
	var members struct {
		Data []setVariable `json:"setVariableData"`
	}

	err := decode(payload, &members)
	if err != nil {
		return apiCall{}, err
	}

	wanted := make([]variable, len(members.Data))
	for index, data := range members.Data {
		wanted[index] = variable{
			Component: data.Component, Variable: data.Variable,
			AttributeType: data.AttributeType, Value: &data.AttributeValue,
		}
	}

	return about(apiSetVariables, wanted), nil
}
