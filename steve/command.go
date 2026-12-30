package steve

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/internal/csms"
)

// commandWait is how long SendCommand waits for an early refusal. SteVe
// answers a command only when the station has answered it.
const commandWait = 2 * time.Second

// operation says how SteVe takes the payload of an action.
type operation struct {
	// fields gives the name in SteVe for each member of the payload. A member
	// inside an object has the name of the object in front, as in
	// "log.remoteLocation".
	fields map[string]string
	// constants are the fields of SteVe that have the same value each time.
	constants map[string]any
}

// numbered stands for a member that SteVe numbers itself.
const numbered = ""

// Names that more than one operation has.
const (
	connectorID   = "connectorId"
	location      = "location"
	retries       = "retries"
	retryInterval = "retryInterval"
	retrieveDate  = "retrieveDateTime"
	installDate   = "installDateTime"
	expiry        = "expiry"
	start         = "start"
	stop          = "stop"
	requestID     = "requestId"
	certType      = "certificateType"
	trigger       = "triggerMessage"
	requested     = "requestedMessage"
	idTag         = "idTag"
	keyMember     = "key"
	configKey     = "customConfKey"
	configValue   = "value"
	listVersion   = "listVersion"
)

// same makes a map in which each name stands for itself.
func same(names ...string) map[string]string {
	fields := make(map[string]string, len(names))
	for _, name := range names {
		fields[name] = name
	}

	return fields
}

// with returns fields with the ones of others.
func with(fields, others map[string]string) map[string]string {
	maps.Copy(fields, others)

	return fields
}

// operations are the actions that SteVe has an API for.
func operations() map[string]operation {
	simple := func(fields map[string]string) operation {
		return operation{fields: fields, constants: nil}
	}

	return map[string]operation{
		"CancelReservation": simple(same("reservationId")),
		"ChangeAvailability": simple(with(same(connectorID),
			map[string]string{"type": "availType"})),
		"ChangeConfiguration": {
			fields: map[string]string{
				keyMember: configKey, "value": configValue,
			},
			constants: map[string]any{"keyType": "CUSTOM"},
		},
		"ClearCache": simple(nil),
		"ClearChargingProfile": {
			fields: with(
				same(connectorID, "chargingProfilePurpose", "stackLevel"),
				map[string]string{"id": profileKey}),
			constants: map[string]any{"filterType": "OtherParameters"},
		},
		"DataTransfer": simple(same("vendorId", "messageId", "data")),
		"ExtendedTriggerMessage": simple(with(same(connectorID),
			map[string]string{requested: trigger})),
		"GetCompositeSchedule": simple(with(
			same(connectorID, "chargingRateUnit"),
			map[string]string{"duration": "durationInSeconds"})),
		"GetConfiguration": simple(map[string]string{keyMember: "confKeyList"}),
		"GetDiagnostics": simple(with(same(location, retries, retryInterval),
			map[string]string{"startTime": start, "stopTime": stop})),
		"GetInstalledCertificateIds": simple(same(certType)),
		"GetLocalListVersion":        simple(nil),
		"GetLog": simple(with(same("logType", retries, retryInterval),
			map[string]string{
				requestID:             numbered,
				"log.remoteLocation":  location,
				"log.oldestTimestamp": start,
				"log.latestTimestamp": stop,
			})),
		"InstallCertificate":    simple(same(certType, "certificate")),
		"RemoteStopTransaction": simple(same("transactionId")),
		"ReserveNow": simple(with(same(connectorID, idTag),
			map[string]string{
				"reservationId": numbered, "expiryDate": expiry,
			})),
		"Reset":                simple(map[string]string{"type": "resetType"}),
		"SignedUpdateFirmware": simple(signedFirmware()),
		"TriggerMessage": simple(with(same(connectorID),
			map[string]string{requested: trigger})),
		"UnlockConnector": simple(same(connectorID)),
		"UpdateFirmware": simple(with(same(location, retries, retryInterval),
			map[string]string{"retrieveDate": retrieveDate})),
	}
}

// signedFirmware are the fields of SignedUpdateFirmware.
func signedFirmware() map[string]string {
	return with(same(retries, retryInterval), map[string]string{
		requestID:                     numbered,
		"firmware.location":           location,
		"firmware.retrieveDateTime":   retrieveDate,
		"firmware.installDateTime":    installDate,
		"firmware.signingCertificate": "signingCertificate",
		"firmware.signature":          "signature",
	})
}

// SendCommand asks SteVe to send the action to the station. A station that is
// not connected is an error.
func (t *Target) SendCommand(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) error {
	t.mu.Lock()
	_, err := t.findStation(ctx, stationID)
	t.mu.Unlock()

	if err != nil {
		return err
	}

	body, err := t.commandBody(ctx, stationID, action, payload)
	if err != nil {
		return err
	}

	body["chargeBoxIdList"] = []string{stationID}

	err = control.InBackground(ctx, commandWait,
		func(ctx context.Context) error { return t.command(ctx, action, body) },
		func(err error) { t.cfg.CommandDone(stationID, action, err) },
	)
	if err != nil {
		return fmt.Errorf("send %s: %w", action, err)
	}

	return nil
}

// outcome is what SteVe says about an operation. The answer of the station is
// not in it: that one is no matter of the adapter.
type outcome struct {
	Exceptions []exception `json:"exceptions"`
}

// exception says why SteVe did not send the request, or got no answer.
type exception struct {
	Message string `json:"exceptionMessage"`
}

// command runs the operation, and waits until the station has answered.
func (t *Target) command(
	ctx context.Context,
	action string,
	body map[string]any,
) error {
	var result outcome

	err := t.call(ctx, http.MethodPost, "/api/v1/operations/"+action,
		body, &result)
	if err != nil {
		return err
	}

	for _, cause := range result.Exceptions {
		return fmt.Errorf("%w: %s", control.ErrCSMSRefused, cause.Message)
	}

	return nil
}

// commandBody turns the payload into the body that SteVe takes.
func (t *Target) commandBody(
	ctx context.Context,
	stationID, action string,
	payload json.RawMessage,
) (map[string]any, error) {
	switch action {
	case "SendLocalList":
		return t.localListBody(ctx, payload)
	case "SetChargingProfile":
		return t.setProfileBody(ctx, payload)
	case "RemoteStartTransaction":
		return t.remoteStartBody(ctx, payload)
	case "DeleteCertificate":
		return t.deleteCertificateBody(ctx, stationID, payload)
	default:
		return t.fieldsBody(ctx, action, payload)
	}
}

// fieldsBody turns a payload whose members SteVe knows by other names.
func (t *Target) fieldsBody(
	ctx context.Context,
	action string,
	payload json.RawMessage,
) (map[string]any, error) {
	members, err := flatten(payload)
	if err != nil {
		return nil, err
	}

	switch action {
	case "ReserveNow":
		err = t.checkParent(ctx, members)
	case "ChangeConfiguration":
		err = decodePassword(members)
	default:
	}

	if err != nil {
		return nil, err
	}

	known, supported := operations()[action]
	if !supported {
		return nil, fmt.Errorf("%w: SteVe has no API that sends this %s",
			control.ErrNotSupported, action)
	}

	return known.body(members)
}

// body gives the members the names of SteVe.
func (o operation) body(members map[string]any) (map[string]any, error) {
	body := make(map[string]any, len(members)+len(o.constants))
	maps.Copy(body, o.constants)

	for _, name := range slices.Sorted(maps.Keys(members)) {
		field, known := o.fields[name]
		if !known {
			return nil, fmt.Errorf("%w: SteVe has no field for %s",
				control.ErrNotSupported, name)
		}

		if field != numbered {
			body[field] = members[name]
		}
	}

	if body[profileKey] != nil {
		body["filterType"] = "ChargingProfileId"
	}

	return body, checkDates(body)
}

// soon is the earliest date that the adapter gives SteVe for "now".
const soon = 5 * time.Second

// checkDates looks for a date that SteVe refuses, because it is not in the
// future. A download or an installation that is due starts as soon as SteVe
// allows. A reservation that is over has no such answer.
func checkDates(body map[string]any) error {
	for _, field := range []string{retrieveDate, installDate, expiry} {
		date, err := time.Parse(time.RFC3339, fmt.Sprint(body[field]))
		if err != nil || date.After(time.Now()) {
			continue
		}

		if field == expiry {
			return fmt.Errorf("%w: SteVe takes only a date in the future as %s",
				control.ErrNotSupported, field)
		}

		body[field] = time.Now().Add(soon).UTC().Format(time.RFC3339Nano)
	}

	return nil
}

// flatten returns the members of the payload. A member inside an object gets
// the name of the object in front.
func flatten(payload json.RawMessage) (map[string]any, error) {
	var members map[string]any

	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()

	err := decoder.Decode(&members)
	if err != nil {
		return nil, fmt.Errorf("decode the payload: %w", err)
	}

	for name, value := range members {
		object, isObject := value.(map[string]any)
		if !isObject {
			continue
		}

		delete(members, name)

		for inner, content := range object {
			members[name+"."+inner] = content
		}
	}

	return members, nil
}

// checkParent takes the parentIdTag out of a ReserveNow when it is the parent
// that SteVe has for the tag: SteVe sends that one by itself.
func (t *Target) checkParent(
	ctx context.Context,
	members map[string]any,
) error {
	const parentIDTag = "parentIdTag"

	parent, set := members[parentIDTag].(string)
	if !set {
		return nil
	}

	name := fmt.Sprint(members[idTag])

	stored, err := t.findTag(ctx, name)
	if err != nil {
		return err
	}

	if stored.ParentIDTag == nil ||
		!strings.EqualFold(*stored.ParentIDTag, parent) {
		return fmt.Errorf("%w: SteVe sends the group that id token %s has",
			control.ErrNotSupported, name)
	}

	delete(members, parentIDTag)

	return nil
}

// decodePassword replaces the hexadecimal form of a new AuthorizationKey by
// its text: SteVe makes the hexadecimal form itself.
func decodePassword(members map[string]any) error {
	if members[keyMember] != "AuthorizationKey" {
		return nil
	}

	text, err := passwordText(fmt.Sprint(members[configValue]))
	if err != nil {
		return err
	}

	members[configValue] = text

	return nil
}

// noEntries is the length of an empty list.
const noEntries = 0

// localList is the payload of SendLocalList.
type localList struct {
	UpdateType  string           `json:"updateType"`
	ListVersion json.Number      `json:"listVersion"`
	Entries     []localListEntry `json:"localAuthorizationList"`
}

type localListEntry struct {
	Info  *tagInfo `json:"idTagInfo"`
	IDTag string   `json:"idTag"`
}

// tagInfo is an IdTagInfo of OCPP 1.6 (section 7.27).
type tagInfo struct {
	ExpiryDate  time.Time `json:"expiryDate"`
	Status      string    `json:"status"`
	ParentIDTag string    `json:"parentIdTag"`
}

// localListBody is the body for SendLocalList. SteVe takes the names of tags,
// and sends what it stores about them.
func (t *Target) localListBody(
	ctx context.Context,
	payload json.RawMessage,
) (map[string]any, error) {
	var list localList

	err := csms.DecodeKnown(payload, &list)
	if err != nil {
		return nil, fmt.Errorf(wrongPayload, err)
	}

	if list.ListVersion == "" {
		return nil, missing(listVersion)
	}

	body := map[string]any{
		listVersion: list.ListVersion, "updateType": list.UpdateType,
	}

	// SteVe sends all its tags in a Full list, and takes no names for it.
	if list.UpdateType == "Full" {
		body["sendEmptyListWhenFull"] = len(list.Entries) == noEntries

		return body, nil
	}

	return body, t.addChangedTags(ctx, body, list.Entries)
}

// addChangedTags gives the body of a Differential list the tags that the
// station stores, and the ones that it removes.
func (t *Target) addChangedTags(
	ctx context.Context,
	body map[string]any,
	entries []localListEntry,
) error {
	stored, removed := []string{}, []string{}

	for _, entry := range entries {
		if entry.Info == nil {
			removed = append(removed, entry.IDTag)

			continue
		}

		err := t.checkInfo(ctx, entry)
		if err != nil {
			return err
		}

		stored = append(stored, entry.IDTag)
	}

	body["addUpdateList"], body["deleteList"] = stored, removed

	return nil
}

// checkInfo returns an error unless SteVe stores the same about the tag as the
// entry says.
func (t *Target) checkInfo(ctx context.Context, entry localListEntry) error {
	row, err := t.findTag(ctx, entry.IDTag)
	if err != nil {
		return err
	}

	if !row.matches(*entry.Info, time.Now()) {
		return fmt.Errorf("%w: SteVe sends what it stores about id token %s, "+
			"which is not what the list says",
			control.ErrNotSupported, entry.IDTag)
	}

	return nil
}

// missing is the error for a payload without a member that SteVe needs.
func missing(member string) error {
	return fmt.Errorf("%w: SteVe sends no request without %s",
		control.ErrNotSupported, member)
}
