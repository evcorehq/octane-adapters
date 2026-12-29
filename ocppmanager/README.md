# ocppmanager

```go
import "github.com/evcorehq/octaneadapters/ocppmanager"
```

Package ocppmanager implements the Octane control contract for [OCPP
Manager](https://github.com/davbauer/ocpp-manager), a small CSMS with OCPP 1.6.
It uses the REST API that the web pages of OCPP Manager use. No code of OCPP
Manager is copied or changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: add a charger with the status Accepted. OCPP Manager keeps
  the station id in lower case, so "CP01" and "cp01" are one station.
- Set the BootNotification answer: the status of the charger.
- Provision an id token with the status Accepted, also with an expiry date: OCPP
  Manager authorizes an id token for one charger, so [Target] adds one
  authorization for each charger, and does so again for each station that comes
  later.
- Provision an id token with the status Blocked: delete its authorizations. OCPP
  Manager answers Blocked to each id token without one.
- Ask the CSMS to send a command: Reset, and UnlockConnector for a connector
  that the station has reported with StatusNotification.

OCPP Manager has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of OCPP 2.0.1
  or 2.1.
- A heartbeat interval for one station. OCPP Manager has one interval for all
  stations.
- An id token with another status, a group or a type.
- Every other command. OCPP Manager starts and stops no transaction, and sends
  ChangeConfiguration only by itself.

Two habits of OCPP Manager matter for a test:

- It loses a message that comes while it still looks up the station that has
  just connected. A station that sends BootNotification at once can get no
  answer.
- It sends three ChangeConfiguration requests before it answers a
  BootNotification, and waits up to 10 seconds for the answers of the station.

The API of OCPP Manager asks for no password. Do not make it public.

OCPP Manager is under the CC BY-NC 4.0 licence, which allows no commercial use.

## Example

Serve the control contract for OCPP Manager. A program passes the Target to
control.Run. OCPP Manager has no Expired id token, so the contract answers 501
to one, and sends no request to OCPP Manager.

```go
package main

import (
    "context"
    "fmt"
    "log/slog"
    "net/http"
    "net/http/httptest"
    "strings"
    "time"

    "github.com/evcorehq/octaneadapters/control"
    "github.com/evcorehq/octaneadapters/ocppmanager"
)

// timeout bounds each request to OCPP Manager.
const timeout = time.Minute

// Serve the control contract for OCPP Manager. A program passes the Target to
// control.Run. OCPP Manager has no Expired id token, so the contract answers
// 501 to one, and sends no request to OCPP Manager.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := ocppmanager.New(ocppmanager.Config{
        HTTPClient: client,
        Logger:     slog.New(slog.DiscardHandler),
        URL:        "http://localhost:3000",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/id-tokens/TAG1",
        strings.NewReader(`{"status":"Expired"}`),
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
| `Logger` | `*slog.Logger` | Logger gets the errors of commands that come after the control call has ended. Required. |
| `URL` | `string` | URL is the address of OCPP Manager. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager#Target) | Target does the operator steps of Octane through the REST API of OCPP Manager. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppmanager#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
