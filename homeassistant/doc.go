// Package homeassistant implements the Octane control contract for the [OCPP
// integration] of [Home Assistant], with OCPP 1.6, 2.0.1 and 2.1. It uses the
// REST API of Home Assistant. No code of Home Assistant or of the integration
// is copied or changed.
//
// Home Assistant adds a charger only after the charger has connected, when a
// person fills in a form. So add the stations before you use this package, each
// with its station id as its name, such as "CP01". The rig of this module
// writes them into the settings of Home Assistant before it starts.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: a look if Home Assistant has it.
//   - Provision an id token with the status Accepted: nothing to do, as long as
//     default_authorization_status in configuration.yaml has its default value,
//     and authorization_list there does not name the id token.
//   - Ask the CSMS to send a command: one of the actions of Home Assistant.
//
// These commands have an action:
//
//   - ChangeAvailability, for the station, and for a connector of a station
//     that has more than one.
//   - ClearChargingProfile, for all profiles or for those of one connector.
//   - DataTransfer, with a vendor, a message id and data.
//   - GetCompositeSchedule.
//   - GetConfiguration, for one key or for all.
//   - RemoteStartTransaction, with a connector and an id token.
//   - RemoteStopTransaction, for a transaction that Home Assistant shows.
//   - Reset, of the type Hard.
//   - SetChargingProfile.
//   - TriggerMessage, without a connector.
//   - UnlockConnector.
//
// Home Assistant has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station that Home Assistant does not have yet, or one with a password
//     or a security profile. A password is a part of the form of the charger.
//   - A station id with other characters than letters, digits, and single "_"
//     and "-" between them. Home Assistant changes the others.
//   - Set the BootNotification answer.
//   - An id token with another status than Accepted, or with an expiry date, a
//     group or a type. Home Assistant reads those from configuration.yaml.
//   - ChangeConfiguration. Home Assistant first asks for the value of the key,
//     and sends the command only when the station knows the key and has another
//     value for it.
//   - GetDiagnostics. Home Assistant sends it only to a station that has told
//     it that it has the profile FirmwareManagement, and says nothing when it
//     does not send it.
//   - UpdateFirmware. Home Assistant takes a number of hours, and not a date.
//   - Every other command, and one with a field that is not in the list above.
//
// After a station has started, Home Assistant asks it for its settings, and
// meanwhile the commands of an operator wait. It does this again after each
// connect, until the station has answered all its questions. So let a new
// station stay connected until then.
//
// Home Assistant answers after the station has answered, so the error of a
// command that comes late goes to the log of the adapter.
//
// [Home Assistant]: https://github.com/home-assistant/core
// [OCPP integration]: https://github.com/lbbrhzn/ocpp
package homeassistant
