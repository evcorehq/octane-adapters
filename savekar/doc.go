// Package savekar implements the Octane control contract for the CSMS of
// [Savekar EV], with OCPP 1.6. It uses the REST API of its backend with the
// account of an operator. No code of the CSMS is copied or changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: /api/chargers. Each charger needs a charging station,
//     which is a site there, so the first call creates one for Octane.
//   - Provision an id token: /api/rfid. An id token is active, which the CSMS
//     answers with Accepted, or not active, which it answers with Invalid.
//   - Ask the CSMS to send a command: /api/ocpp has one call for each of
//     ChangeConfiguration, GetConfiguration, RemoteStartTransaction,
//     RemoteStopTransaction, Reset, TriggerMessage and UnlockConnector.
//
// The CSMS has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of OCPP
//     2.0.1 or 2.1.
//   - A station id that is a number. The CSMS takes a number in the address of
//     the WebSocket for its own number of a charger.
//   - Set the BootNotification answer.
//   - An id token with an expiry date, a group or a type, or with another
//     status than Accepted and Invalid.
//   - Every other command, and a field that the call for the command does not
//     take, such as the charging profile of RemoteStartTransaction.
//
// The CSMS takes OCPP 1.6 on port 9220, and its REST API is on port 3000. It
// loses a message that arrives in the first milliseconds of a connection, so a
// BootNotification that Octane sends at once often gets no answer. The adapter
// cannot change that.
//
// [Savekar EV]: https://github.com/savekar-ev
package savekar
