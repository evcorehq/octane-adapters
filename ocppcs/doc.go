// Package ocppcs implements the Octane control contract for OCPP CS of Apostol
// (apostoldevel/ocpp-cs), with OCPP 1.6 and 2.0.1. It uses the REST API that
// OCPP CS documents on its page /docs/. OCPP CS code is never changed.
//
// OCPP CS runs alone, or it asks another program for its answers through a
// webhook or PostgreSQL. This adapter is for OCPP CS alone, so that each answer
// that Octane reads is one of OCPP CS itself.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: OCPP CS takes each station that connects, so the
//     adapter only remembers the id.
//   - Provision an id token: nothing to do for the status Accepted. OCPP CS
//     accepts each id token.
//   - Ask the CSMS to send a command: /api/v1/ChargePoint/{station}/{action}.
//     OCPP CS sends the payload as it is, and answers when the station has
//     answered.
//
// OCPP CS has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of OCPP
//     2.1. OCPP CS takes the last one as a station of OCPP 1.6.
//   - Set the BootNotification answer.
//   - An id token with another status than Accepted, or with an expiry date, a
//     group or an account.
//   - UnlockConnector of OCPP 2.0.1 for another connector than 1. OCPP CS
//     always sends connector 1 of the EVSE.
//   - Each command that OCPP CS does not know for the version of the station,
//     such as the ones of the OCPP 1.6 Security Whitepaper.
//
// OCPP CS knows a station only after it has connected. A command before that
// gets [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a
// registered station, and
// [github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for another
// one.
package ocppcs
