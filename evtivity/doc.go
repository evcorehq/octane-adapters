// Package evtivity implements the Octane control contract for EVtivity CSMS
// 0.1.56, through its public REST API only. EVtivity code is never changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: GET /v1/stations finds it, POST /v1/stations creates
//     it. A blocked station is unblocked and a pending one is approved, so the
//     CSMS accepts its BootNotification under each registration policy. PATCH
//     /v1/stations/{id} sets the security profile and the password. EVtivity
//     gives a connected station no lower profile, so the adapter waits up to 10
//     seconds until EVtivity notices that the station disconnected.
//   - Provision an id token: GET, POST, PATCH and DELETE /v1/tokens.
//   - Ask the CSMS to send a command: POST
//     /v1/ocpp/commands/v16/{action} for a station of OCPP 1.6, and
//     /v1/ocpp/commands/v21/{action} for one of OCPP 2.0.1 or 2.1. A new
//     password goes to POST /v1/stations/{id}/credentials and a new security
//     profile to PATCH /v1/stations/{id}: EVtivity refuses the first one as a
//     command, and does not learn the second one from it.
//
// EVtivity stops a transaction of a token that belongs to no driver. So each
// accepted token gets the same driver, which [Target] makes when it is absent.
//
// EVtivity sends commands of its own after a boot, such as SetVariables with
// its meter value interval, or GetBaseReport. No setting stops them, and OCPP
// allows them. A station of Octane answers them.
//
// EVtivity has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - Set the BootNotification answer. A station has no interval of its own:
//     EVtivity sends the interval of its settings, which it keeps for a minute.
//     It refuses the connection of a blocked station, so it answers no
//     BootNotification with Rejected.
//   - The group of a token, and the account of a driver.
//   - A password with other characters than letters, digits and *-_=:+|@. in a
//     station of OCPP 1.6.
//   - The organizationName of a client certificate.
//   - The operations of OCPP 2.1 for limits, charging profiles and payments.
package evtivity
