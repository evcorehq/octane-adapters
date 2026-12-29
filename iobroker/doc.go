// Package iobroker implements the Octane control contract for [ioBroker.ocpp],
// the OCPP server of ioBroker, with OCPP 1.6. It uses the REST API of ioBroker,
// [ioBroker.simple-api]. No code of ioBroker is copied or changed.
//
// ioBroker.ocpp keeps each station as a set of states. A new value of a state
// makes it send a command. It keeps no list of stations and no list of id
// tokens for all stations: it accepts each station, and each id token as long
// as the state authList of the station is empty.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: nothing to do.
//   - Provision an id token with the status Accepted: nothing to do.
//   - Ask the CSMS to send a command: a new value for one of the states below.
//
// These commands have a state:
//
//   - ChangeAvailability.
//   - ChangeConfiguration, for a key that the station has reported.
//     ioBroker.ocpp asks a station for its keys about three seconds after it
//     connects.
//   - ClearChargingProfile, for all profiles of one connector.
//   - RemoteStartTransaction, with a connector and the id token "ioBroker",
//     which ioBroker.ocpp always sends.
//   - Reset.
//
// ioBroker.ocpp has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of OCPP
//     2.0.1 or 2.1. ioBroker.ocpp has one password for all stations.
//   - A station id with other characters than letters, digits, "_", "-" and
//     ":". ioBroker changes some of them.
//   - Set the BootNotification answer.
//   - An id token with another status than Accepted, or with an expiry date, a
//     group or a type.
//   - Every other command. ioBroker.ocpp sends TriggerMessage and
//     GetConfiguration when a station connects, and not when an operator asks.
//     It stops a transaction by its connector, and not by its number.
//
// ioBroker does not tell if a station got a command. It writes that to its log.
//
// [ioBroker.ocpp]: https://github.com/iobroker-community-adapters/ioBroker.ocpp
// [ioBroker.simple-api]: https://github.com/ioBroker/ioBroker.simple-api
package iobroker
