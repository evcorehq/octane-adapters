package control

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/evcorehq/ocpp16types"
)

// maxBodyBytes caps a request body at 1 MiB. Every OCPP payload is far
// smaller; SendLocalList with a long list is the biggest.
const maxBodyBytes = 1 << 20

// Error codes of the control contract.
const (
	codeInvalidRequest = "invalid_request"
	codeUnauthorized   = "unauthorized"
	codeUnknownStation = "unknown_station"
	codeNotSupported   = "not_supported"
	codeCSMSRefused    = "csms_refused"
	codeUnavailable    = "csms_unavailable"
)

// Path parameters.
const (
	paramStationID = "stationId"
	paramIDTag     = "idTag"
	paramAction    = "action"
)

// queryVersion is the query parameter with the OCPP version of a command. The
// body is the payload of the command, so it has no place for the version.
const queryVersion = "ocppVersion"

const (
	// tokensEqual is what subtle.ConstantTimeCompare returns for equal
	// tokens.
	tokensEqual = 1
	// minInterval is the lowest BootNotification interval, in seconds.
	minInterval = 0
)

// NewHandler returns a handler that serves the control contract, version
// 1, with target. When token is not empty, every request must carry the
// header "Authorization: Bearer <token>"; a request without it gets
// 401 unauthorized.
func NewHandler(target Target, token string) http.Handler {
	contract := &handler{target: target}
	mux := http.NewServeMux()
	mux.HandleFunc(
		"PUT /v1/stations/{stationId}",
		contract.registerStation,
	)
	mux.HandleFunc(
		"PUT /v1/stations/{stationId}/boot-notification",
		contract.setBootNotification,
	)
	mux.HandleFunc(
		"PUT /v1/id-tokens/{idTag}",
		contract.provisionIDToken,
	)
	mux.HandleFunc(
		"POST /v1/stations/{stationId}/commands/{action}",
		contract.sendCommand,
	)
	mux.HandleFunc(
		"PUT /v1/stations/{stationId}/transaction-limit",
		contract.limitTransaction,
	)
	mux.HandleFunc(
		"PUT /v1/stations/{stationId}/charging-profiles",
		contract.provideChargingProfiles,
	)
	mux.HandleFunc(
		"POST /v1/stations/{stationId}/payments",
		contract.pay,
	)
	mux.HandleFunc(
		"POST /v1/stations/{stationId}/qr-code-scans",
		contract.scanQRCode,
	)

	if token == "" {
		return mux
	}

	return requireToken(mux, token)
}

// requireToken answers 401 to every request without the bearer token.
func requireToken(next http.Handler, token string) http.Handler {
	want := []byte("Bearer " + token)

	return http.HandlerFunc(
		func(writer http.ResponseWriter, req *http.Request) {
			got := []byte(req.Header.Get("Authorization"))
			if subtle.ConstantTimeCompare(got, want) != tokensEqual {
				writeError(writer, http.StatusUnauthorized,
					codeUnauthorized, "missing or wrong bearer token")

				return
			}

			next.ServeHTTP(writer, req)
		},
	)
}

type handler struct {
	target Target
}

// The security profiles (OCPP 1.6 Security Whitepaper section 2.1). 0 means
// none.
const (
	minSecurityProfile = 0
	maxSecurityProfile = 3
)

type registerStationBody struct {
	BasicAuthPassword *string `json:"basicAuthPassword"`
	OCPPVersion       string  `json:"ocppVersion"`
	SerialNumber      string  `json:"serialNumber"`
	OrganizationName  string  `json:"organizationName"`
	SecurityProfile   int     `json:"securityProfile"`
}

var errSecurityProfile = errors.New("securityProfile")

// checkSecurity checks the security profile and the password.
func (b registerStationBody) checkSecurity() error {
	if b.SecurityProfile < minSecurityProfile ||
		b.SecurityProfile > maxSecurityProfile {
		return fmt.Errorf("%w %d: want %d to %d", errSecurityProfile,
			b.SecurityProfile, minSecurityProfile, maxSecurityProfile)
	}

	if b.BasicAuthPassword == nil {
		return nil
	}

	return checkPassword(b.OCPPVersion, *b.BasicAuthPassword)
}

func (h *handler) registerStation(
	writer http.ResponseWriter,
	req *http.Request,
) {
	var body registerStationBody
	if !readJSON(writer, req, &body) {
		return
	}

	if !checkVersion(writer, body.OCPPVersion) {
		return
	}

	err := body.checkSecurity()
	if err != nil {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			err.Error())

		return
	}

	station := Station{
		OCPPVersion:       body.OCPPVersion,
		SecurityProfile:   body.SecurityProfile,
		BasicAuthPassword: body.BasicAuthPassword,
		SerialNumber:      body.SerialNumber,
		OrganizationName:  body.OrganizationName,
	}

	password, err := h.register(
		req.Context(), req.PathValue(paramStationID), station)
	if err != nil || password == "" {
		writeResult(writer, http.StatusNoContent, err)

		return
	}

	//nolint:errchkjson,gosec // a string cannot fail; Octane needs the password
	answer, _ := json.Marshal(passwordBody{Password: password})
	writeBody(writer, http.StatusOK, answer)
}

// checkVersion checks the OCPP version of a station, of an id token or of a
// command. On failure it writes the error answer and returns false.
func checkVersion(writer http.ResponseWriter, version string) bool {
	versions := []string{Version16, Version201, Version21}

	switch {
	case version == "":
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			"ocppVersion is required")
	case !slices.Contains(versions, version):
		writeError(writer, http.StatusNotImplemented, codeNotSupported,
			fmt.Sprintf("ocppVersion %q: this adapter supports %s",
				version, strings.Join(versions, ", ")))
	default:
		return true
	}

	return false
}

// register registers the station, and returns the password that the CSMS made,
// if it did.
func (h *handler) register(
	ctx context.Context,
	stationID string,
	station Station,
) (string, error) {
	maker, ok := h.target.(PasswordMaker)
	if !ok {
		//nolint:wrapcheck // the kind of the error is the answer
		return "", h.target.RegisterStation(ctx, stationID, station)
	}

	//nolint:wrapcheck // the kind of the error is the answer
	return maker.RegisterStationPassword(ctx, stationID, station)
}

type bootNotificationBody struct {
	Status   string `json:"status"`
	Interval *int   `json:"interval"`
}

func (h *handler) setBootNotification(
	writer http.ResponseWriter,
	req *http.Request,
) {
	var body bootNotificationBody
	if !readJSON(writer, req, &body) {
		return
	}

	status, err := ocpp16types.ParseRegistrationStatus(body.Status)
	if err != nil {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			"status: "+err.Error())

		return
	}

	if body.Interval != nil && *body.Interval < minInterval {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			"interval: must not be negative")

		return
	}

	answer := BootNotification{Status: status, Interval: body.Interval}
	err = h.target.SetBootNotification(
		req.Context(), req.PathValue(paramStationID), answer)
	writeResult(writer, http.StatusNoContent, err)
}

func (h *handler) sendCommand(writer http.ResponseWriter, req *http.Request) {
	version := req.URL.Query().Get(queryVersion)
	if !checkVersion(writer, version) {
		return
	}

	action := req.PathValue(paramAction)
	if !isCSMSAction(version, action) {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			fmt.Sprintf("action %q: a CSMS sends no such action in OCPP %s",
				action, version))

		return
	}

	payload, ok := readObject(writer, req)
	if !ok {
		return
	}

	err := h.target.SendCommand(
		req.Context(), req.PathValue(paramStationID), action, payload)
	writeResult(writer, http.StatusAccepted, err)
}

// readObject reads a request body that must be one JSON object, of any
// shape. On failure it writes the 400 answer and returns false.
func readObject(
	writer http.ResponseWriter,
	req *http.Request,
) (json.RawMessage, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(writer, req.Body, maxBodyBytes))

	var object map[string]json.RawMessage
	if err == nil {
		err = json.Unmarshal(body, &object)
	}

	if err == nil && object == nil {
		err = errNotObject
	}

	if err != nil {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			"body: "+err.Error())

		return nil, false
	}

	return body, true
}

// errNotObject is the answer to a body that is JSON null instead of an object.
var errNotObject = errors.New("must be a JSON object")

// errNull is the answer to a member that is JSON null. No member of the
// contract allows it: a request leaves out a member without a value.
var errNull = errors.New("must not be null")

// readJSON decodes the request body into dst and refuses fields that
// dst does not define, and fields that are null. On failure it writes the 400
// answer and returns false.
func readJSON(writer http.ResponseWriter, req *http.Request, dst any) bool {
	body, ok := readObject(writer, req)
	if !ok {
		return false
	}

	err := decodeStrict(body, dst)
	if err != nil {
		writeError(writer, http.StatusBadRequest, codeInvalidRequest,
			"body: "+err.Error())

		return false
	}

	return true
}

func decodeStrict(body []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(dst)
	if err != nil {
		return err //nolint:wrapcheck // the caller names the body
	}

	var members map[string]json.RawMessage

	_ = json.Unmarshal(body, &members) // the body is an object by now
	for member, value := range members {
		if string(value) == "null" {
			return fmt.Errorf("%s: %w", member, errNull)
		}
	}

	return nil
}

// writeResult writes the success status, or the error answer that err
// asks for.
func writeResult(writer http.ResponseWriter, success int, err error) {
	switch {
	case err == nil:
		writer.WriteHeader(success)
	case errors.Is(err, ErrUnknownStation):
		writeError(writer, http.StatusNotFound, codeUnknownStation, err.Error())
	case errors.Is(err, ErrCSMSUnavailable):
		writeError(writer, http.StatusServiceUnavailable, codeUnavailable,
			err.Error())
	case errors.Is(err, ErrNotSupported):
		writeError(writer, http.StatusNotImplemented, codeNotSupported,
			err.Error())
	default:
		writeError(writer, http.StatusBadGateway, codeCSMSRefused, err.Error())
	}
}

// passwordBody is the answer with the password that the CSMS made.
type passwordBody struct {
	Password string `json:"basicAuthPassword"`
}

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func writeError(writer http.ResponseWriter, status int, code, msg string) {
	//nolint:errchkjson // errorBody holds only strings: Marshal cannot fail
	answer, _ := json.Marshal(errorBody{Error: code, Message: msg})
	writeBody(writer, status, answer)
}

func writeBody(writer http.ResponseWriter, status int, body []byte) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write(body)
}
