// Package dallmann implements the Octane control contract for OCPP.Core 1.10.0
// of dallmann consulting, with OCPP 1.6, 2.0.1 and 2.1. It uses the server API
// of OCPP.Core for commands, and the web pages of its management for stations
// and tags, because the API has no call for them. OCPP.Core code is never
// changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: the form of the page /Home/ChargePoint, with the id
//     of the station as the user name when it has a password. OCPP.Core accepts
//     the BootNotification of each station that it knows, in each OCPP version.
//   - Provision an id token: the form of the page /Home/ChargeTag. An Expired
//     tag without a date gets one in the past. An Invalid tag is deleted.
//   - Ask the CSMS to send a command: /API/{command}/{station} of the server.
//     The list below has the commands.
//
// These are the commands that OCPP.Core has an API for:
//
//   - Reset: only Soft in OCPP 1.6, and only OnIdle of the whole station in
//     OCPP 2.x.
//   - UnlockConnector: in OCPP 2.x only connector 1 of an EVSE.
//   - RemoteStartTransaction with a connector, and RequestStartTransaction with
//     an EVSE and an id token of the type ISO14443. OCPP.Core refuses a tag
//     that is not Accepted.
//   - GetConfiguration, ChangeConfiguration, GetVariables, SetVariables and
//     GetBaseReport.
//
// OCPP.Core numbers some requests itself: the remoteStartId of
// RequestStartTransaction and the requestId of GetBaseReport. A story reads the
// number on the wire.
//
// OCPP.Core has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - Set the BootNotification answer.
//   - Security profiles 2 and 3. OCPP.Core does not store that a station must
//     use TLS, and it knows a client certificate by its thumbprint only.
//   - A password that is not text of 1 to 50 printable ASCII characters.
//   - A station id or an id token with a slash, or that is "@". OCPP.Core uses
//     "@" for a new row.
//   - An id token with an account, or with another status than Accepted,
//     Blocked, Expired and Invalid.
//   - An expiry date that is not midnight UTC. OCPP.Core stores a day, and the
//     tag is valid until the end of it in the time zone of the server. So run
//     the server in UTC, as its image does.
//   - RemoteStopTransaction and RequestStopTransaction. The API takes a
//     connector in place of the transaction.
//   - SetChargingProfile and ClearChargingProfile. OCPP.Core sends one fixed
//     profile that has only a limit.
//   - Each other command.
//
// OCPP.Core 1.10.0 does not store a new AuthorizationKey that a station
// accepts: an operator types it on the page of the station. The adapter does
// not do that in its place, so a story of a password change fails.
//
// OCPP.Core has no type for a tag, so a tag answers for an id token of each
// type. It also reads the id token of a station only up to the first
// underscore.
package dallmann
