// Package codetics implements the Octane control contract for Codetics OCPP
// 1.0.0, through its public HTTP API only. Codetics OCPP code is never changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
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
//     SetChargingProfile, ClearChargingProfile and UpdateDynamicSchedule go to
//     /api/v1/stations/{id}/charging-profiles first, because the CSMS keeps
//     only the profiles that this address sends.
//   - Limit the transaction: PUT /api/v1/transactions/{id}/limits for the
//     running transaction, or PUT /api/v1/stations/{id}/transaction-limits for
//     the next one.
//   - Pay at a terminal, or scan a valid QR code: POST
//     /api/v1/stations/{id}/commands/remote-start with a DirectPayment token
//     and the limits, as the payment provider does. A QR code with a fault
//     goes to POST /api/v1/payments/qr/validate, which must refuse it.
//
// The CSMS calculates the cost of each station, until the station gets a
// tariff: with SetDefaultTariff, or in the account of a driver. Then the
// adapter sets the cost_mode of the station to Local. Config.CostMode sets one
// mode for all stations instead.
//
// These parts of a request have no place in Codetics OCPP, and the adapter
// ignores them:
//
//   - The interval of the BootNotification answer. It is a setting of the whole
//     CSMS (HEARTBEAT_INTERVAL_SECS).
//   - The serial number and the organizationName of a client certificate. The
//     CSMS compares the commonName with the identity of the station, and the
//     organizationName with a setting of the whole CSMS (OCPP_CSO_NAME).
//
// Codetics OCPP has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - Whether an EV gets a charging profile for its needs.
//   - An id token with another status than Accepted, Blocked, Expired or
//     Invalid.
//   - A group of OCPP 2.x with another type than Central. The CSMS sends each
//     group with the type Central.
//   - A driver who may not use bidirectional charging. ALLOW_BIDIRECTIONAL of
//     the CSMS allows it to each driver, and the adapter expects that.
package codetics
