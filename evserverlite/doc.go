// Package evserverlite implements the Octane control contract for EV
// Supervision Lite (codetics-software/ev-server-lite), with OCPP 1.6 and 2.0.1.
// It uses the REST API of the server, as its web dashboard does. The code of
// the server is never changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: /api/v1/stations. The station then has security
//     profile 0, and its BootNotification is Accepted. The server must run with
//     OCPP_ALLOW_UNAUTHENTICATED=true, or it refuses such a station.
//   - Set the BootNotification answer: the boot policy of the station.
//   - Provision an id token: /api/v1/tokens, with an expiry date and a group. A
//     Blocked token is one that is not enabled, an Expired one has an expiry
//     date in the past, and an Invalid one is deleted. The server looks at the
//     id alone and gives the same answer for each type of OCPP 2.0.1.
//   - Ask the CSMS to send a command: /api/v1/stations/{id}/commands. The
//     server takes the payload of OCPP, and sends it within about a second.
//     InstallCertificate and DeleteCertificate of OCPP 1.6 have a path of their
//     own.
//
// The server has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, because the server makes
//     the password itself. A station of OCPP 2.1.
//   - The interval of a BootNotification answer. The server can store one, but
//     it then also sends a ChangeConfiguration.
//   - An id token of the types MacAddress and NoAuthorization, one with an
//     account, or one with a character that the server does not take.
//   - CertificateSigned, SetNetworkProfile, the certificate commands of OCPP
//     2.0.1, and a change of a setting that has to do with security.
//
// The server keeps a command for a station that is not connected. The adapter
// returns [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] instead,
// so that no command reaches a later story.
//
// The server allows 10 sign-ins of one user in 15 minutes, so the adapter signs
// in once and keeps the token. It also allows each station 60 connections in
// 15 minutes.
package evserverlite
