//go:build !unit && !integration

package evserverlite_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	changeKey    = "ChangeConfiguration"
	setVariables = "SetVariables"
	setNetwork   = "SetNetworkProfile"
	install      = "InstallCertificate"
	remoteDelete = "DeleteCertificate"
	extended     = "ExtendedTriggerMessage"
	one6         = control.Version16

	//nolint:gosec // a request
	newSecret = "POST /api/v1/stations/CP01/secret/remote"
	roots     = "POST /api/v1/stations/CP01/iso15118/install-roots"

	network = `{"configurationSlot":2,"connectionData":{` +
		`"ocppInterface":"Wired0","securityProfile":2}}`
	priority = `{"setVariableData":[{"component":{"name":"OCPPCommCtrlr"},` +
		`"variable":{"name":"NetworkConfigurationPriority"},` +
		`"attributeValue":"2,1"}]}`
)

// sentTo is the request with a command of OCPP.
func sentTo(route, action, version, payload string) string {
	return route + ` {"action":"` + action + `","ocppVersion":"` + version +
		`","payload":` + payload + `}`
}

// The server has a path of its own for each command that has to do with
// security.
func TestTarget_SendCommand_Security(t *testing.T) {
	t.Parallel()

	const (
		plainKey = `{"key":"HeartbeatInterval","value":"60"}`
		signOne  = `{"requestedMessage":"SignChargePointCertificate"}`
		boot     = `{"requestedMessage":"BootNotification"}`
		hashes   = `{"certificateHashData":{}}`
		maker    = `{"certificateType":"ManufacturerRootCertificate",` +
			`"certificate":"A"}`
		central = `{"certificateType":"CentralSystemRootCertificate",` +
			`"certificate":"A"}`
	)

	for name, test := range map[string]struct{ action, payload, call string }{
		"profile": {
			changeKey, `{"key":"SecurityProfile","value":"2"}`,
			setSecurity + ` {"securityProfile":2,"sendToStation":true}`,
		},
		"another key": {
			changeKey, plainKey, sentTo(send, changeKey, one6, plainKey),
		},
		"network": {
			setNetwork, network, setSecurity + ` {"configurationSlot":2,` +
				`"ocppInterface":"Wired0","securityProfile":2,` +
				`"sendToStation":true}`,
		},
		"variables": {
			setVariables, priority, sentTo(send, setVariables, one6, priority),
		},
		"root of the maker": {
			install, maker, sentTo(certificate, install, one6, maker),
		},
		"root of the CSMS": {
			install, `{"certificateType":"CSMSRootCertificate",` +
				`"certificate":"A"}`,
			sentTo(certificate, install, one6, central),
		},
		"root of Plug and Charge": {
			install, `{"certificateType":"V2GRootCertificate"}`, roots,
		},
		"delete": {
			remoteDelete, hashes,
			sentTo(certificate, remoteDelete, one6, hashes),
		},
		"new certificate": {
			extended, signOne, sentTo(certificate, extended, one6, signOne),
		},
		"another message": {
			extended, boot, sentTo(send, extended, one6, boot),
		},
	} {
		fake := newServer(map[string]reply{
			roots: {body: noFields, status: http.StatusOK},
		})

		err := start(t, fake).SendCommand(t.Context(), stationID, test.action,
			json.RawMessage(test.payload))
		checkError(t, name, err, nil)
		checkCalls(t, name, fake, find, test.call)
	}
}

// After SetNetworkProfile, the server sends the new priority and the Reset by
// itself.
func TestTarget_SendCommand_NewNetworkProfile(t *testing.T) {
	t.Parallel()

	fake := newServer(map[string]reply{
		find: {body: online2, status: http.StatusOK},
	})
	target := start(t, fake)

	for _, sent := range []struct{ action, payload string }{
		{setNetwork, network},
		{setVariables, noFields},
		{setVariables, priority},
		{resetAction, softReset},
		{resetAction, softReset},
	} {
		err := target.SendCommand(t.Context(), stationID, sent.action,
			json.RawMessage(sent.payload))
		checkError(t, sent.action, err, nil)
	}

	checkCalls(t, setNetwork, fake,
		find, setSecurity+` {"configurationSlot":2,"ocppInterface":"Wired0",`+
			`"securityProfile":2,"sendToStation":true}`,
		find, sentTo(send, setVariables, "2.0.1", noFields),
		find,
		find,
		find, sentTo(send, resetAction, "2.0.1", softReset))
}

// The server takes the old password until the operator revokes it.
func TestTarget_SendCommand_Password(t *testing.T) {
	t.Parallel()

	const (
		events = "GET /api/v1/stations/CP01/events"
		revoke = "POST /api/v1/stations/CP01/secret/revoke-previous"
		key    = `{"key":"AuthorizationKey","value":"00"}`
		name   = `{"setVariableData":[{"component":{"name":"SecurityCtrlr"},` +
			`"variable":{"name":"BasicAuthPassword"},"attributeValue":"a"}]}`
	)

	for status, test := range map[string]struct {
		action, payload string
		calls           []string
	}{
		accepted: {
			changeKey, key, []string{find, newSecret, events, revoke},
		},
		"Rejected": {
			setVariables, name, []string{find, newSecret, events},
		},
	} {
		done := make(chan error)
		ok := reply{body: noFields, status: http.StatusOK}
		fake := newServer(map[string]reply{
			newSecret: ok, revoke: ok, events: {
				body: `{"items":[{"status":"Received"},` +
					`{"status":"PasswordRotation` + status + `"}]}`,
				status: http.StatusOK,
			},
		})

		err := startWith(t, fake, func(_, _ string, err error) { done <- err }).
			SendCommand(t.Context(), stationID, test.action,
				json.RawMessage(test.payload))
		checkError(t, status, err, nil)
		checkError(t, status, <-done, nil)
		checkCalls(t, status, fake, test.calls...)
	}
}

func TestTarget_SendCommand_WrongSecurity(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ action, payload string }{
		{changeKey, noObject},
		{changeKey, `{"key":"SecurityProfile","value":"two"}`},
		{setNetwork, noObject},
		{install, noObject},
	} {
		err := start(t, newServer(nil)).SendCommand(t.Context(), stationID,
			test.action, json.RawMessage(test.payload))
		checkError(t, test.action, err, control.ErrNotSupported)
	}
}
