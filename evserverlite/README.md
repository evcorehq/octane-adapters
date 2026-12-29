# evserverlite

```go
import "github.com/evcorehq/octaneadapters/evserverlite"
```

Package evserverlite implements the Octane control contract for EV Supervision
Lite (codetics-software/ev-server-lite), with OCPP 1.6 and 2.0.1. It uses the
REST API of the server, as its web dashboard does. The code of the server is
never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: /api/v1/stations. The station then has security profile 0,
  and its BootNotification is Accepted. The server must run with
  OCPP_ALLOW_UNAUTHENTICATED=true, or it refuses such a station.
- Set the BootNotification answer: the boot policy of the station.
- Provision an id token: /api/v1/tokens, with an expiry date and a group. A
  Blocked token is one that is not enabled, an Expired one has an expiry date in
  the past, and an Invalid one is deleted. The server looks at the id alone and
  gives the same answer for each type of OCPP 2.0.1.
- Ask the CSMS to send a command: /api/v1/stations/{id}/commands. The server
  takes the payload of OCPP, and sends it within about a second.
  InstallCertificate and DeleteCertificate of OCPP 1.6 have a path of their own.

The server has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, because the server makes the
  password itself. A station of OCPP 2.1.
- The interval of a BootNotification answer. The server can store one, but it
  then also sends a ChangeConfiguration.
- An id token of the types MacAddress and NoAuthorization, one with an account,
  or one with a character that the server does not take.
- CertificateSigned, SetNetworkProfile, the certificate commands of OCPP 2.0.1,
  and a change of a setting that has to do with security.

The server keeps a command for a station that is not connected. The adapter
returns [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] instead, so
that no command reaches a later story.

The server allows 10 sign-ins of one user in 15 minutes, so the adapter signs in
once and keeps the token. It also allows each station 60 connections in 15
minutes.

## Example

Serve the control contract for EV Supervision Lite. A program passes the Target
to control.Run. The server makes the password of a station itself, so the
contract answers 501 to a station that has one, and sends no request to the
server.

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
// Target to control.Run. The server makes the password of a station itself, so
// the contract answers 501 to a station that has one, and sends no request to
// the server.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := evserverlite.New(evserverlite.Config{
        HTTPClient: client,
        URL:        "http://localhost:8080",
        Tenant:     "codetics",
        Email:      "admin@example.com",
        Password:   "the password",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/stations/CP01",
        strings.NewReader(`{"ocppVersion":"1.6","securityProfile":1,`+
            `"basicAuthPassword":"30313233343536373839616263646566"}`),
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
