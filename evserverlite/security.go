package evserverlite

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

// The names of the settings and certificates that the server has its own paths
// for.
const (
	profileKey   = "SecurityProfile"
	passwordKey  = "AuthorizationKey"
	priorityName = "OCPPCommCtrlr.NetworkConfigurationPriority"

	passwordVariable = "SecurityCtrlr.BasicAuthPassword"

	centralRoot = "CentralSystemRootCertificate"
	csmsRoot    = "CSMSRootCertificate"
	v2gRoot     = "V2GRootCertificate"
	moRoot      = "MORootCertificate"

	certificateCommands = "/certificate/commands"
	installRoots        = "/iso15118/install-roots"
)

const (
	// noWait is for a request whose early errors the caller does not need.
	noWait    = 0
	firstItem = 0
	oneItem   = 1
	// passwordWait bounds how long a station can take to accept a password.
	passwordWait = 2 * time.Minute
	// passwordPoll is the time between two looks at its answer.
	passwordPoll = 200 * time.Millisecond
)

// security is the security profile that a station must use.
type security struct {
	Slot      *int   `json:"configurationSlot,omitempty"`
	Interface string `json:"ocppInterface,omitempty"`
	Profile   int    `json:"securityProfile"`
	// SendToStation asks the server to tell the station about it.
	SendToStation bool `json:"sendToStation"`
}

// provisioned is the answer for a new station.
type provisioned struct {
	Secret string `json:"secret"`
}

// networkProfile is a SetNetworkProfile, as far as the server takes it.
type networkProfile struct {
	Connection connectionData `json:"connectionData"`
	Slot       int            `json:"configurationSlot"`
}

type connectionData struct {
	Interface string `json:"ocppInterface"`
	Profile   int    `json:"securityProfile"`
}

// setVariables is a SetVariables, as far as it names the variables.
type setVariables struct {
	Data []variableData `json:"setVariableData"`
}

type variableData struct {
	Component named `json:"component"`
	Variable  named `json:"variable"`
}

// named is a component or a variable.
type named struct {
	Name string `json:"name"`
}

// secured does the commands that have to do with security: the server has a
// path of its own for each of them. It returns false for any other command.
func (t *Target) secured(
	ctx context.Context,
	stationID string,
	cmd command,
) (bool, error) {
	path := stationPath(stationID)

	switch cmd.Action {
	case "ChangeConfiguration":
		return t.changeSecurity(ctx, stationID, cmd.Payload)
	case "SetNetworkProfile":
		return true, t.setNetworkProfile(ctx, stationID, cmd.Payload)
	case "SetVariables", resetAction:
		if onlyVariable(cmd.Payload) == passwordVariable {
			return true, t.changePassword(ctx, stationID)
		}

		return t.takeSentByServer(stationID, cmd), nil
	case "InstallCertificate":
		return true, t.installCertificate(ctx, path, cmd)
	case "DeleteCertificate", "ExtendedTriggerMessage":
		if cmd.Action == "ExtendedTriggerMessage" &&
			!asksForCertificate(cmd.Payload) {
			return false, nil
		}

		return true, t.send(
			ctx, http.MethodPost, path+certificateCommands, cmd, nil)
	default:
		return false, nil
	}
}

// changeSecurity changes the password or the security profile of a station with
// OCPP 1.6. The server makes the new password itself.
func (t *Target) changeSecurity(
	ctx context.Context,
	stationID string,
	payload json.RawMessage,
) (bool, error) {
	var setting struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	err := decode(payload, &setting)
	if err != nil {
		return true, err
	}

	switch setting.Key {
	case passwordKey:
		return true, t.changePassword(ctx, stationID)
	case profileKey:
		profile, err := strconv.Atoi(setting.Value)
		if err != nil {
			return true, fmt.Errorf("%w: security profile %q",
				control.ErrNotSupported, setting.Value)
		}

		return true, t.send(ctx, http.MethodPut,
			stationPath(stationID)+securityPath, security{
				Slot: nil, Interface: "", Profile: profile,
				SendToStation: true,
			}, nil)
	default:
		return false, nil
	}
}

// changePassword asks the server to give the station a new password. The server
// goes on to take the old one too, until the station uses the new one or the
// operator revokes the old one. So changePassword revokes it when the station
// has accepted the new one.
func (t *Target) changePassword(ctx context.Context, stationID string) error {
	path := stationPath(stationID)

	err := t.send(ctx, http.MethodPost, path+"/secret/remote", nil, nil)
	if err != nil {
		return err
	}

	err = control.InBackground(ctx, noWait,
		func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, passwordWait)
			defer cancel()

			return t.revokePassword(ctx, path)
		},
		func(err error) {
			t.cfg.CommandDone(stationID, "revoke the old password", err)
		},
	)
	if err != nil {
		return fmt.Errorf("revoke the old password: %w", err)
	}

	return nil
}

// revokePassword revokes the old password when the station has accepted the new
// one. When it refuses the new one, the old one stays.
func (t *Target) revokePassword(ctx context.Context, path string) error {
	status := rotationWaits

	for status == rotationWaits {
		time.Sleep(passwordPoll)

		var events stationEvents

		err := t.send(ctx, http.MethodGet,
			path+"/events?type=SECURITY&limit=20", nil, &events)
		if err != nil {
			return err
		}

		status = events.rotation()
	}

	if status != rotationDone {
		return nil
	}

	return t.send(
		ctx, http.MethodPost, path+"/secret/revoke-previous", nil, nil)
}

// The events of a station that gets a new password.
const (
	rotation      = "PasswordRotation"
	rotationWaits = rotation + "Requested"
	rotationDone  = rotation + "Accepted"
)

// stationEvents are the last events of a station, the newest one first.
type stationEvents struct {
	Items []stationEvent `json:"items"`
}

// rotation returns the newest state of the new password. The station can report
// security events of its own meanwhile.
func (e stationEvents) rotation() string {
	for _, event := range e.Items {
		if strings.HasPrefix(event.Status, rotation) {
			return event.Status
		}
	}

	return rotationWaits
}

type stationEvent struct {
	Status string `json:"status"`
}

// setNetworkProfile asks for a higher security profile. The server then sends
// SetNetworkProfile with the address of its settings, and after the answer the
// new priority and a Reset.
func (t *Target) setNetworkProfile(
	ctx context.Context,
	stationID string,
	payload json.RawMessage,
) error {
	var profile networkProfile

	err := decode(payload, &profile)
	if err != nil {
		return err
	}

	err = t.send(ctx, http.MethodPut, stationPath(stationID)+securityPath,
		security{
			Slot: &profile.Slot, Interface: profile.Connection.Interface,
			Profile: profile.Connection.Profile, SendToStation: true,
		}, nil)
	if err == nil {
		t.raising.Store(stationID, true)
	}

	return err
}

// takeSentByServer tells whether the server sends the command by itself,
// because the station gets a new network profile. A second one would end the
// change. The Reset is the last command of the change, so the adapter sends a
// later one.
func (t *Target) takeSentByServer(stationID string, cmd command) bool {
	_, raising := t.raising.Load(stationID)
	if !raising {
		return false
	}

	if cmd.Action == resetAction {
		t.raising.Delete(stationID)

		return true
	}

	return onlyVariable(cmd.Payload) == priorityName
}

// onlyVariable returns the names of the component and the variable that a
// SetVariables sets, or "" when it sets none or more than one.
func onlyVariable(payload json.RawMessage) string {
	var request setVariables

	err := decode(payload, &request)
	if err != nil || len(request.Data) != oneItem {
		return ""
	}

	data := request.Data[firstItem]

	return data.Component.Name + "." + data.Variable.Name
}

// installCertificate installs the certificate at the station. The server takes
// a certificate of the CSMS or of the manufacturer from the operator. The roots
// of Plug and Charge are files of the server, which it sends together.
func (t *Target) installCertificate(
	ctx context.Context,
	path string,
	cmd command,
) error {
	var request struct {
		Type        string `json:"certificateType"`
		Certificate string `json:"certificate"`
	}

	err := decode(cmd.Payload, &request)
	if err != nil {
		return err
	}

	switch request.Type {
	case v2gRoot, moRoot:
		return t.send(ctx, http.MethodPost, path+installRoots, nil, nil)
	case csmsRoot:
		// The server takes the name of OCPP 1.6 and translates it.
		request.Type = centralRoot
	default:
	}

	cmd.Payload, err = json.Marshal(request)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}

	return t.send(ctx, http.MethodPost, path+certificateCommands, cmd, nil)
}

// asksForCertificate tells whether the request asks the station for a request
// for a new certificate.
func asksForCertificate(payload json.RawMessage) bool {
	var request struct {
		Message string `json:"requestedMessage"`
	}

	err := decode(payload, &request)

	return err == nil && request.Message == "SignChargePointCertificate"
}

// passwordForm returns the password of the server in the form of the contract:
// hexadecimal for OCPP 1.6, the text itself for OCPP 2.0.1.
func passwordForm(version, secret string) string {
	if version == control.Version16 {
		return hex.EncodeToString([]byte(secret))
	}

	return secret
}

// decode reads a payload of the contract.
func decode(payload json.RawMessage, into any) error {
	err := json.Unmarshal(payload, into)
	if err != nil {
		return fmt.Errorf("%w: read the payload: %w",
			control.ErrNotSupported, err)
	}

	return nil
}
