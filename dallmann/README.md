# dallmann

```go
import "github.com/evcorehq/octaneadapters/dallmann"
```

Package dallmann implements the Octane control contract for OCPP.Core 1.10.0 of
dallmann consulting, with OCPP 1.6, 2.0.1 and 2.1. It uses the server API of
OCPP.Core for commands, and the web pages of its management for stations and
tags, because the API has no call for them. OCPP.Core code is never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: the form of the page /Home/ChargePoint, with the id of the
  station as the user name when it has a password. OCPP.Core accepts the
  BootNotification of each station that it knows, in each OCPP version.
- Provision an id token: the form of the page /Home/ChargeTag. An Expired tag
  without a date gets one in the past. An Invalid tag is deleted.
- Ask the CSMS to send a command: /API/{command}/{station} of the server. The
  list below has the commands.

These are the commands that OCPP.Core has an API for:

- Reset: only Soft in OCPP 1.6, and only OnIdle of the whole station in OCPP
  2.x.
- UnlockConnector: in OCPP 2.x only connector 1 of an EVSE.
- RemoteStartTransaction with a connector, and RequestStartTransaction with an
  EVSE and an id token of the type ISO14443. OCPP.Core refuses a tag that is not
  Accepted.
- GetConfiguration, ChangeConfiguration, GetVariables, SetVariables and
  GetBaseReport.

OCPP.Core numbers some requests itself: the remoteStartId of
RequestStartTransaction and the requestId of GetBaseReport. A story reads the
number on the wire.

OCPP.Core has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- Set the BootNotification answer.
- Security profiles 2 and 3. OCPP.Core does not store that a station must use
  TLS, and it knows a client certificate by its thumbprint only.
- A password that is not text of 1 to 50 printable ASCII characters.
- A station id or an id token with a slash, or that is "@". OCPP.Core uses "@"
  for a new row.
- An id token with an account, or with another status than Accepted, Blocked,
  Expired and Invalid.
- An expiry date that is not midnight UTC. OCPP.Core stores a day, and the tag
  is valid until the end of it in the time zone of the server. So run the server
  in UTC, as its image does.
- RemoteStopTransaction and RequestStopTransaction. The API takes a connector in
  place of the transaction.
- SetChargingProfile and ClearChargingProfile. OCPP.Core sends one fixed profile
  that has only a limit.
- Each other command.

OCPP.Core 1.10.0 does not store a new AuthorizationKey that a station accepts:
an operator types it on the page of the station. The adapter does not do that in
its place, so a story of a password change fails.

OCPP.Core has no type for a tag, so a tag answers for an id token of each type.
It also reads the id token of a station only up to the first underscore.

## Example

Serve the control contract for OCPP.Core. A program passes the Target to
control.Run. This CSMS has no API to scan a QR code, so the contract answers 501
there and sends no request to it.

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
    "github.com/evcorehq/octaneadapters/dallmann"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for OCPP.Core. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := dallmann.New(dallmann.Config{
        HTTPClient:    client,
        CommandDone:   func(_, _ string, _ error) {},
        ServerURL:     "http://localhost:8081",
        APIKey:        "a key",
        ManagementURL: "http://localhost:8082",
        User:          "admin",
        Password:      "a password",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPost,
        "/v1/stations/CS001/qr-code-scans",
        strings.NewReader(`{"evseId":1}`),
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
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each command that was still running when SendCommand returned. |
| `ServerURL` | `string` | ServerURL is the address of OCPP.Core.Server, such as <http://localhost:8081>. |
| `APIKey` | `string` | APIKey is ApiKey of OCPP.Core.Server. |
| `ManagementURL` | `string` | ManagementURL is the address of OCPP.Core.Management, such as <http://localhost:8082>. |
| `User` | `string` | User and Password sign in to the management. The user is an administrator. |
| `Password` | `string` |  |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann#Target) | Target does the operator steps of Octane in OCPP.Core. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/dallmann#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
