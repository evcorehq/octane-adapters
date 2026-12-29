// Package chargerocpp implements the Octane control contract for the CSMS of
// Charger-OCPP (Cyb0rg42/Charger-OCPP), with OCPP 1.6. It uses the API that the
// web pages of the CSMS use. The code of Charger-OCPP is never changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: nothing to send, because the CSMS takes each
//     station. The adapter only remembers the id.
//   - Set the BootNotification answer: nothing to do for the status Accepted,
//     which is the only answer of the CSMS.
//   - Provision an id token: an Accepted or Blocked id token becomes an RFID
//     card, with POST /api/rfid-upload and PUT /api/rfid/{id}. For the status
//     Invalid the adapter deletes the card, because the CSMS answers Invalid
//     for each id token without one.
//   - Ask the CSMS to send a command: POST /api/command/{station}/{command}.
//     The CSMS answers when the station has answered, or after 10 seconds.
//
// The CSMS can send nine commands: ChangeAvailability, ChangeConfiguration,
// ClearCache, GetConfiguration, RemoteStartTransaction, RemoteStopTransaction,
// Reset, TriggerMessage and UnlockConnector.
//
// The CSMS has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of another
//     OCPP version than 1.6.
//   - The BootNotification answers Pending and Rejected, and an interval. The
//     CSMS has one heartbeat interval for all stations.
//   - The id token status Expired, an expiry date and a group.
//   - Each other command, and a charging profile in RemoteStartTransaction.
//
// The CSMS knows a station only while it is connected. A command at another
// time gets [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a
// registered station, and
// [github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for another
// one.
package chargerocpp
