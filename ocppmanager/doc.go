// Package ocppmanager implements the Octane control contract for
// [OCPP Manager], a small CSMS with OCPP 1.6. It uses the REST API that the web
// pages of OCPP Manager use. No code of OCPP Manager is copied or changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: add a charger with the status Accepted. OCPP Manager
//     keeps the station id in lower case, so "CP01" and "cp01" are one station.
//   - Set the BootNotification answer: the status of the charger.
//   - Provision an id token with the status Accepted, also with an expiry date:
//     OCPP Manager authorizes an id token for one charger, so [Target] adds one
//     authorization for each charger, and does so again for each station that
//     comes later.
//   - Provision an id token with the status Blocked: delete its authorizations.
//     OCPP Manager answers Blocked to each id token without one.
//   - Ask the CSMS to send a command: Reset, and UnlockConnector for a
//     connector that the station has reported with StatusNotification.
//
// OCPP Manager has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of OCPP
//     2.0.1 or 2.1.
//   - A heartbeat interval for one station. OCPP Manager has one interval for
//     all stations.
//   - An id token with another status, a group or a type.
//   - Every other command. OCPP Manager starts and stops no transaction, and
//     sends ChangeConfiguration only by itself.
//
// Two habits of OCPP Manager matter for a test:
//
//   - It loses a message that comes while it still looks up the station that
//     has just connected. A station that sends BootNotification at once can get
//     no answer.
//   - It sends three ChangeConfiguration requests before it answers a
//     BootNotification, and waits up to 10 seconds for the answers of the
//     station.
//
// The API of OCPP Manager asks for no password. Do not make it public.
//
// OCPP Manager is under the CC BY-NC 4.0 licence, which allows no commercial
// use.
//
// [OCPP Manager]: https://github.com/davbauer/ocpp-manager
package ocppmanager
