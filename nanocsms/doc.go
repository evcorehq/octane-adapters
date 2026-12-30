// Package nanocsms implements the Octane control contract for nano-csms
// (starepravo/nano-csms), with OCPP 1.6. It uses the API that the web page of
// nano-csms uses. The code of nano-csms is never changed.
//
// nano-csms is a server for one charger at home. It takes each station that
// connects, and accepts each id token.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: nothing to send, because nano-csms takes each
//     station. The adapter only remembers the id.
//   - Set the BootNotification answer: nothing to do for the status Accepted,
//     which is the only answer of nano-csms.
//   - Provision an id token: nothing to do for the status Accepted.
//   - Ask the CSMS to send a command: POST /api/call. nano-csms checks the
//     payload against the JSON schema of OCPP 1.6, sends it as it is, and
//     answers when the station has answered.
//
// nano-csms has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of another
//     OCPP version than 1.6.
//   - The BootNotification answers Pending and Rejected, and an interval.
//   - An id token with another status than Accepted, or with an expiry date, a
//     group, a type or an account.
//   - The commands of the OCPP 1.6 Security Whitepaper.
//
// nano-csms knows a station only after it has connected. A command before that
// gets [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a
// registered station, and
// [github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for another
// one.
package nanocsms
