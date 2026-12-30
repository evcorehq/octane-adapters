# evserverlite

```go
import "github.com/evcorehq/octaneadapters/evserverlite"
```

Package evserverlite implements the Octane control contract for EV Supervision
Lite (codetics-software/ev-server-lite), with OCPP 1.6 and 2.0.1. It uses the
REST API of the server, as its web dashboard does. The code of the server is
never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: /api/v1/stations, and the path /security below it for the
  security profile. The server makes the password of a station itself, so
  RegisterStation returns that one. In OCPP 1.6 the server wrongly compares its
  hexadecimal digits with the password in the connection request, not the bytes
  that they stand for. So it refuses a station that follows the specification.
  The BootNotification of the station is Accepted. The server must run with
  OCPP_ALLOW_UNAUTHENTICATED=true, or it refuses a station without a password.
- Set the BootNotification answer: the boot policy of the station.
- Provision an id token: /api/v1/tokens, with an expiry date and a group. A
  Blocked token is one that is not enabled, an Expired one has an expiry date in
  the past, and an Invalid one is deleted. The server looks at the id alone and
  gives the same answer for each type of OCPP 2.0.1.
- Ask the CSMS to send a command: /api/v1/stations/{id}/commands. The server
  takes the payload of OCPP, and sends it within about a second. The commands
  for certificates have paths of their own.
- A new password: the server makes and sends it. The server goes on to take the
  old one, so the adapter revokes that one when the station has accepted the new
  one.
- A new security profile: the path /security. The server sends
  SetNetworkProfile, the new priority and the Reset itself, so the adapter sends
  no second ones.

The adapter ignores the interval of a BootNotification answer, and the server
sends the one of its settings. The server can store another one, but it then
also sends a ChangeConfiguration.

The server has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station of OCPP 2.1.
- An id token of the types MacAddress and NoAuthorization, one with an account,
  or one with a character that the server does not take.
- A group of OCPP 2.0.1 with another type than Central. The server sends each
  group with the type Central.
- A change of another setting that has to do with security.
- ReserveNow of OCPP 2.0.1 without an EVSE. The server sends it, but fails to
  store the answer, and then sends no command to any station any more.

The server has no TLS. Its guide puts a proxy in front, which gives the server
the client certificate of a station with security profile 3 in a header.

The server sends the roots of Plug and Charge together, from files of its own.
So a request for one of the two makes it send both.

The server keeps a command for a station that is not connected. The adapter
returns [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] instead, so
that no command reaches a later story.

The server allows 10 sign-ins of one user in 15 minutes, so the adapter signs in
once and keeps the token. It also allows each station 60 connections in 15
minutes.

## Example

Serve the control contract for EV Supervision Lite. A program passes the Target
to control.Run. The server has no OCPP 2.1, so the contract answers 501 to such
a station, and sends no request to the server.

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
    "github.com/evcorehq/octaneadapters/evserverlite"
)

// timeout bounds each request to the server.
const timeout = time.Minute

// Serve the control contract for EV Supervision Lite. A program passes the
// Target to control.Run. The server has no OCPP 2.1, so the contract answers
// 501 to such a station, and sends no request to the server.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := evserverlite.New(evserverlite.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        URL:         "http://localhost:8080",
        Tenant:      "codetics",
        Email:       "admin@example.com",
        Password:    "the password",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/stations/CP01",
        strings.NewReader(`{"ocppVersion":"2.1","securityProfile":0}`),
    )
    request.Header.Set("Authorization", "Bearer a secret token")

    answer := httptest.NewRecorder()
    handler.ServeHTTP(answer, request)
    fmt.Println(answer.Code, strings.Contains(
        answer.Body.String(), "not_supported",
    ))
}
```

Output:

```text
501 true
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. Required. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each change of a password, which ends after SendCommand has returned. Required. |
| `URL` | `string` | URL is the address of the server, without /api/v1. Required. |
| `Tenant` | `string` | Tenant is the short name of the workspace. It is also in the address for stations. Required. |
| `Email` | `string` | Email and Password are the ones of an administrator. Required. |
| `Password` | `string` |  |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite#Target) | Target does the operator steps of Octane through the REST API of EV Supervision Lite. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/evserverlite#Target
[github.com/evcorehq/octaneadapters/control.ErrCSMSRefused]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
