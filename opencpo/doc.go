// Package opencpo implements the Octane control contract for OpenCPO Core, the
// OCPP server of OpenCPO, with OCPP 1.6. It uses the REST API of OpenCPO Core
// with the management key. OpenCPO Core code is never changed.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: /api/v1/chargers. OpenCPO Core accepts the
//     BootNotification of each station.
//   - Provision an id token: /api/v1/auth for the status, and /api/v1/tokens
//     for the time it expires. An Expired token without a date gets one in the
//     past. An Invalid token is revoked.
//   - Ask the CSMS to send a command: /api/v1/chargers/{station}/command, which
//     sends each action with the payload as it is.
//
// OpenCPO Core has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station with a password or a security profile, and a station of OCPP
//     2.1.
//   - Set the BootNotification answer.
//   - An id token of OCPP 2.x. OpenCPO Core reads those from a table that only
//     an OCPI partner can fill.
//   - An id token with a group or an account, or with another status than
//     Accepted, Blocked, Expired and Invalid.
//   - A command to a station of OCPP 2.0.1. OpenCPO Core sends commands to
//     stations of OCPP 1.6 only.
//
// OpenCPO Core takes OCPP 1.6 on port 9100, and OCPP 2.0.1 on port 9201. It
// refuses more than 120 requests per minute with the HTTP status 429. For a run
// of many stories, set a higher RATE_LIMIT_DEFAULT in its environment.
package opencpo
