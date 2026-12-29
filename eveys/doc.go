// Package eveys implements the Octane control contract for the gateway of
// Eveys (eveys-mobility/OCPP), with OCPP 1.6. It uses the REST API of the
// gateway. The code of the gateway is never changed.
//
// The gateway does not decide itself which stations and id tokens are allowed.
// It asks a backend, over HTTP. The adapter is that backend: [Target.Backend]
// answers what the operator steps have set. The setting
// EVEYS_OCPP_BACKEND_BASE_URL of the gateway must have its address.
//
// [Target] implements [github.com/evcorehq/octaneadapters/control.Target]:
//
//   - Register a station: the backend admits the station from then on. A
//     password goes to the gateway with PUT
//     /api/v1/charge-points/{station}/credentials.
//   - Set the BootNotification answer: the backend answers with the status and
//     the interval.
//   - Provision an id token: the backend answers with the status, the expiry
//     date and the group. An id token that no step has set is Invalid.
//   - Ask the CSMS to send a command: POST
//     /api/v1/charge-points/{station}/commands/{command}. The gateway answers
//     when the station has answered, or after 30 seconds.
//
// The gateway numbers the reservationId of ReserveNow itself. It sends its own
// number in place of the one of the request. A story reads the number on the
// wire.
//
// When a station answers a command with a CALLERROR, the gateway answers with
// HTTP 500 and no reason. The adapter cannot tell this from a failure of the
// gateway, so the step fails.
//
// The gateway does not store a new AuthorizationKey that a station accepts. An
// operator sets it again on the credentials path, so the adapter does that when
// the station has accepted the command.
//
// The gateway has no TLS. Its guide puts a proxy in front, so a station of
// security profile 2 is one of profile 1 behind that proxy.
//
// The gateway has no API for these steps, so they get
// [github.com/evcorehq/octaneadapters/control.ErrNotSupported]:
//
//   - A station of another OCPP version than 1.6, and security profile 3: the
//     gateway reads no client certificate.
//   - A password that is not text, and a password for a station that has never
//     connected. The gateway stores none before that.
//   - DeleteCertificate. The gateway wants the SHA-256 of the whole
//     certificate, which the request does not have.
//   - RemoteStartTransaction with a charging profile.
//   - A field that the gateway drops: a connectorId, an id, a stackLevel,
//     retries or a retryInterval of 0, and an empty text.
//
// # Settings of the gateway
//
// These settings of the gateway change what a story sees:
//
//   - EVEYS_OCPP_AUTO_AUTHORIZE_BACKEND_DEVICES must be true. Without it, an
//     operator admits each new station by hand after it has connected.
//   - EVEYS_OCPP_BACKEND_AUTHORIZE_CACHE_ENABLED should be false. With the
//     cache, the gateway gives the old answer to an id token for 30 seconds
//     after a change.
//   - EVEYS_OCPP_OCPP_CFG_POST_BOOT_PUSH_ENABLED should be false. With the
//     push, the gateway sends nine ChangeConfiguration requests to each station
//     after each boot, next to the command of a story.
//   - EVEYS_OCPP_IP_RATE_LIMIT_REQUESTS_PER_MINUTE must be high when all
//     stations have one address. The default blocks an address for an hour
//     after 100 connections in a minute.
package eveys
