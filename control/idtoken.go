package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocpp201types"
	"github.com/evcorehq/ocpp21types"
)

var (
	// errConcurrentTx is the answer to a token status of ConcurrentTx. It
	// comes from a running transaction, not from token data, so the contract
	// leaves it out (Octane ADR 0021).
	errConcurrentTx = errors.New(
		"status: ConcurrentTx is not a stored token status")
	// errOnly16 is the answer to a token of OCPP 2.x with a parentIdTag.
	errOnly16 = errors.New("parentIdTag: only OCPP 1.6 has it")
	// errOnly2 is the answer to an idTag with fields of an IdTokenType.
	errOnly2 = errors.New("type and groupIdToken: OCPP 1.6 has neither")
	// errOnly21 is the answer to a token of another version with an account.
	errOnly21 = errors.New("account: only OCPP 2.1 has it")
	// errNoGroup is the answer to a groupIdToken without an idToken. The spec
	// allows an empty one for the type NoAuthorization only, which is no group.
	errNoGroup = errors.New("idToken: is required")
	// errNoType is the answer to a token of OCPP 2.x without a type.
	errNoType = errors.New("type: is required in OCPP 2.x")
)

const (
	// wrongID is the message about the idTag in the path.
	wrongID = "idTag: %w"
	// wrongBodyID is the message about the idToken of an IdTokenType.
	wrongBodyID = "idToken: %w"
)

type idTokenBody struct {
	OCPPVersion string  `json:"ocppVersion"`
	Status      string  `json:"status"`
	ExpiryDate  *string `json:"expiryDate"`
	ParentIDTag *string `json:"parentIdTag"`
	Type        *string `json:"type"`
	// GroupIDToken is an IdTokenType, as in the IdTokenInfoType of OCPP 2.x.
	GroupIDToken *groupIDToken `json:"groupIdToken"`
	// Account is a JSON object of OCPP 2.1.
	Account map[string]json.RawMessage `json:"account"`
}

type groupIDToken struct {
	IDToken string `json:"idToken"`
	Type    string `json:"type"`
}

func (h *handler) provisionIDToken(
	writer http.ResponseWriter,
	req *http.Request,
) {
	var body idTokenBody
	if !readJSON(writer, req, &body) ||
		!checkVersion(writer, body.OCPPVersion) {
		return
	}

	idToken := req.PathValue(paramIDTag)

	token, err := parseIDTokenBody(idToken, body)
	if err != nil {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			err.Error())

		return
	}

	err = h.target.ProvisionIDToken(req.Context(), idToken, token)
	writeResult(writer, http.StatusNoContent, err)
}

// parseIDTokenBody checks the request "provision an id token" against the rules
// of its OCPP version.
func parseIDTokenBody(idToken string, body idTokenBody) (IDToken, error) {
	if body.Account != nil && body.OCPPVersion != Version21 {
		return IDToken{}, errOnly21
	}

	var err error

	switch body.OCPPVersion {
	case Version16:
		err = checkIDToken16(idToken, body)
	case Version201:
		err = checkIDToken2(idToken, body, rules201())
	default:
		err = checkIDToken2(idToken, body, rules21())
	}

	if err != nil {
		return IDToken{}, err
	}

	expiry, err := parseExpiryDate(body.ExpiryDate)
	if err != nil {
		return IDToken{}, err
	}

	token := IDToken{
		OCPPVersion: body.OCPPVersion, Status: body.Status,
		ExpiryDate: expiry, Type: valueOf(body.Type),
		GroupID: valueOf(body.ParentIDTag), GroupType: "", Account: nil,
	}

	if body.GroupIDToken != nil {
		token.GroupID = body.GroupIDToken.IDToken
		token.GroupType = body.GroupIDToken.Type
	}

	if body.Account != nil {
		//nolint:errchkjson // it was JSON a moment ago
		token.Account, _ = json.Marshal(body.Account)
	}

	return token, nil
}

// valueOf returns the text, or "" for a member that the request did not set.
func valueOf(text *string) string {
	if text == nil {
		return ""
	}

	return *text
}

// checkIDToken16 checks an idTag and its IdTagInfo (OCPP 1.6, sections 7.27 and
// 7.28).
func checkIDToken16(idToken string, body idTokenBody) error {
	if body.Type != nil || body.GroupIDToken != nil {
		return errOnly2
	}

	_, err := ocpp16types.NewCiString20Type(idToken)
	if err != nil {
		return fmt.Errorf(wrongID, err)
	}

	status, err := ocpp16types.ParseAuthorizationStatus(body.Status)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	if status == ocpp16types.AuthorizationStatusConcurrentTx {
		return errConcurrentTx
	}

	return checkOptional("parentIdTag", body.ParentIDTag,
		checkWith(ocpp16types.NewCiString20Type))
}

// rules2 are the checks that OCPP 2.0.1 and OCPP 2.1 do each in their own way.
type rules2 struct {
	// idToken checks an IdTokenType with this idToken and type.
	idToken func(idToken, kind string) error
	// status checks an AuthorizationStatusEnumType.
	status func(status string) error
	// dateTime checks a cacheExpiryDateTime.
	dateTime func(value string) error
}

// checkIDToken2 checks an id token of OCPP 2.x and its IdTokenInfoType.
func checkIDToken2(idToken string, body idTokenBody, rules rules2) error {
	if body.ParentIDTag != nil {
		return errOnly16
	}

	if valueOf(body.Type) == "" {
		return errNoType
	}

	err := rules.idToken(idToken, *body.Type)
	if err != nil {
		return err
	}

	err = rules.status(body.Status)
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}

	// The value is the same in each version.
	if body.Status == string(
		ocpp201types.AuthorizationStatusEnumTypeConcurrentTx) {
		return errConcurrentTx
	}

	return errors.Join(
		checkOptional("expiryDate", body.ExpiryDate, rules.dateTime),
		checkGroup(body.GroupIDToken, rules),
	)
}

// checkGroup checks the groupIdToken, an IdTokenType like the id token.
func checkGroup(group *groupIDToken, rules rules2) error {
	if group == nil {
		return nil
	}

	var err error

	switch {
	case group.IDToken == "":
		err = errNoGroup
	case group.Type == "":
		err = errNoType
	default:
		err = rules.idToken(group.IDToken, group.Type)
	}

	if err != nil {
		return fmt.Errorf("groupIdToken: %w", err)
	}

	return nil
}

// checkOptional checks the value of a member that the request can leave out.
func checkOptional(
	member string,
	value *string,
	check func(string) error,
) error {
	if value == nil {
		return nil
	}

	err := check(*value)
	if err != nil {
		return fmt.Errorf("%s: %w", member, err)
	}

	return nil
}

// rules201 are the rules of OCPP 2.0.1 Part 2: sections 2.28 (IdTokenType), 3.3
// (AuthorizationStatusEnumType) and 3.1 (time format).
func rules201() rules2 {
	return rules2{
		idToken: idTokenType201,
		status: checkWith(
			ocpp201types.ParseAuthorizationStatusEnumType),
		dateTime: checkWith(ocpp201types.NewDateTime),
	}
}

// rules21 are the rules of OCPP 2.1 Part 2: sections 2.61 (IdTokenType), 3.3
// (AuthorizationStatusEnumType) and 3.1 (time format).
func rules21() rules2 {
	return rules2{
		idToken: idTokenType21,
		status: checkWith(
			ocpp21types.ParseAuthorizationStatusEnumType),
		dateTime: checkWith(ocpp21types.NewDateTime),
	}
}

// checkWith makes a check of a constructor: it drops the value.
func checkWith[T any](construct func(string) (T, error)) func(string) error {
	return func(text string) error {
		_, err := construct(text)

		return err
	}
}

func idTokenType201(idToken, kind string) error {
	identifier, err := ocpp201types.NewIdentifierString36(idToken)
	if err != nil {
		return fmt.Errorf(wrongBodyID, err)
	}

	typ, err := ocpp201types.ParseIdTokenEnumType(kind)
	if err != nil {
		return fmt.Errorf("type: %w", err)
	}

	_, err = ocpp201types.NewIdTokenType(ocpp201types.IdTokenTypeFields{
		IdToken: identifier, Type: typ, AdditionalInfo: nil, CustomData: nil,
	})
	if err != nil {
		return fmt.Errorf(wrongBodyID, err)
	}

	return nil
}

func idTokenType21(idToken, kind string) error {
	identifier, err := ocpp21types.NewIdentifierString255(idToken)
	if err != nil {
		return fmt.Errorf(wrongBodyID, err)
	}

	typ, err := ocpp21types.NewString20(kind)
	if err != nil {
		return fmt.Errorf("type: %w", err)
	}

	_, err = ocpp21types.NewIdTokenType(ocpp21types.IdTokenTypeFields{
		IdToken: identifier, Type: typ, AdditionalInfo: nil, CustomData: nil,
	})
	if err != nil {
		return fmt.Errorf(wrongBodyID, err)
	}

	return nil
}

func parseExpiryDate(value *string) (*ocpp16types.DateTime, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // no expiry date is not an error
	}

	expiry, err := ocpp16types.NewDateTime(*value)
	if err != nil {
		return nil, fmt.Errorf("expiryDate: %w", err)
	}

	return &expiry, nil
}
