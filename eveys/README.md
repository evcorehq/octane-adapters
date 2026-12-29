# eveys

```go
import "github.com/evcorehq/octaneadapters/eveys"
```

Package eveys implements the Octane control contract for the gateway of Eveys
(eveys-mobility/OCPP), with OCPP 1.6. It uses the REST API of the gateway. The
code of the gateway is never changed.

The gateway does not decide itself which stations and id tokens are allowed. It
asks a backend, over HTTP. The adapter is that backend: [Target.Backend] answers
what the operator steps have set. The setting EVEYS_OCPP_BACKEND_BASE_URL of the
gateway must have its address.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: the backend admits the station from then on. A password
  goes to the gateway with PUT /api/v1/charge-points/{station}/credentials.
- Set the BootNotification answer: the backend answers with the status and the
  interval.
- Provision an id token: the backend answers with the status, the expiry date
  and the group. An id token that no step has set is Invalid.
- Ask the CSMS to send a command: POST
  /api/v1/charge-points/{station}/commands/{command}. The gateway answers when
  the station has answered, or after 30 seconds.

The gateway numbers the reservationId of ReserveNow itself. It sends its own
number in place of the one of the request. A story reads the number on the wire.

When a station answers a command with a CALLERROR, the gateway answers with HTTP
500 and no reason. The adapter cannot tell this from a failure of the gateway,
so the step fails.

The gateway does not store a new AuthorizationKey that a station accepts. An
operator sets it again on the credentials path, so the adapter does that when
the station has accepted the command.

The gateway has no TLS. Its guide puts a proxy in front, so a station of
security profile 2 is one of profile 1 behind that proxy.

The gateway has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station of another OCPP version than 1.6, and security profile 3: the
  gateway reads no client certificate.
- A password that is not text, and a password for a station that has never
  connected. The gateway stores none before that.
- DeleteCertificate. The gateway wants the SHA-256 of the whole certificate,
  which the request does not have.
- RemoteStartTransaction with a charging profile.
- A field that the gateway drops: a connectorId, an id, a stackLevel, retries or
  a retryInterval of 0, and an empty text.

The package reference also explains:

- [Settings of the gateway](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#hdr-Settings_of_the_gateway)

## Example

Serve the control contract for the gateway of Eveys, and the backend that the
gateway asks. A program passes the Target to control.Run and serves the backend
on another address. Here a step blocks an id token, and then the gateway asks
about it.

```go
package main

import (
    "context"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"
    "time"

    "github.com/evcorehq/octaneadapters/control"
    "github.com/evcorehq/octaneadapters/eveys"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for the gateway of Eveys, and the backend that the
// gateway asks. A program passes the Target to control.Run and serves the
// backend on another address. Here a step blocks an id token, and then the
// gateway asks about it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := eveys.New(eveys.Config{
        HTTPClient:   client,
        CommandDone:  func(_, _ string, _ error) {},
        URL:          "http://localhost:8080",
        Token:        "the token of the REST API",
        BackendToken: "the token of the gateway",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    step := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
        strings.NewReader(`{"ocppVersion":"1.6","status":"Blocked"}`),
    )
    step.Header.Set("Authorization", "Bearer a secret token")

    answer := httptest.NewRecorder()
    control.NewHandler(target, "a secret token").ServeHTTP(answer, step)
    fmt.Println(answer.Code)

    question := httptest.NewRequestWithContext(
        context.Background(), http.MethodPost, "/api/eveys/authorize",
        strings.NewReader(`{"id_tag":"AABBCC","cp_id":"CP01"}`),
    )
    question.Header.Set("Authorization", "Bearer the token of the gateway")

    answer = httptest.NewRecorder()
    target.Backend().ServeHTTP(answer, question)
    fmt.Println(strings.Contains(answer.Body.String(), `"status":"Blocked"`))
}
```

Output:

```text
204
true
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests to the gateway. Required. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each command that was still running when SendCommand returned. Required. |
| `URL` | `string` | URL is the address of the REST API of the gateway. Required. |
| `Token` | `string` | Token is one of the tokens in EVEYS_OCPP_REST_INBOUND_TOKENS of the gateway. Required. |
| `BackendToken` | `string` | BackendToken is EVEYS_OCPP_BACKEND_TOKEN of the gateway, which it sends to [Target.Backend]. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#Target) | Target does the operator steps of Octane for the gateway of Eveys. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target.Backend]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#Target.Backend
[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/eveys#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
