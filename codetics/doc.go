// Package codetics implements the Octane control contract for Codetics OCPP
// 1.0.0, through its public HTTP API only. Codetics OCPP code is never changed.
//
// [Target] implements [github.com/evcorehq/octane-adapters/control.Target]:
//
//   - Register a station: PATCH /api/v1/stations/{id}, or POST
//     /api/v1/stations when it is absent, with its OCPP version and its
//     security profile. PUT /api/v1/stations/{id}/password sets the password,
//     and clears it when the request has none. A station whose settings a
//     command changed gets DELETE /api/v1/stations/{id} first, because the CSMS
//     keeps those settings.
//   - Set the BootNotification answer: the member boot_policy of PATCH
//     /api/v1/stations/{id}.
//   - Provision an id token: PUT /api/v1/id-tokens. In the account of a driver,
//     the balance is the prepaid balance of the token, and the tariff goes to
//     PUT /api/v1/tariffs/{id} first.
//   - Ask the CSMS to send a command: POST
//     /api/v1/stations/{id}/ocpp/{action}, which takes the payload of the spec.
//   - Limit the transaction: PUT /api/v1/transactions/{id}/limits for the
//     running transaction, or PUT /api/v1/stations/{id}/transaction-limits for
//     the next one.
//
// Codetics OCPP has one way to show the cost for each station. Config.CostMode
// sets it, because the contract has no field for it.
//
// Codetics OCPP has no API for these steps, so they get
// [github.com/evcorehq/octane-adapters/control.ErrNotSupported]:
//
//   - The interval of the BootNotification answer, and whether an EV gets a
//     charging profile for its needs. Both are settings of the whole CSMS.
//   - The serial number and the organizationName of a client certificate. The
//     CSMS learns the first one from the BootNotification, and the second one
//     is a setting of the whole CSMS.
//   - An id token with another status than Accepted, Blocked, Expired or
//     Invalid, and the energy transfer modes of a driver.
//   - A payment, at a terminal or with a QR code. The CSMS leaves the payment
//     page to the company that uses it.
package codetics
