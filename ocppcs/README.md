# ocppcs

```go
import "github.com/evcorehq/octaneadapters/ocppcs"
```

Package ocppcs implements the Octane control contract for OCPP CS of Apostol
(apostoldevel/ocpp-cs), with OCPP 1.6 and 2.0.1. It uses the REST API that OCPP
CS documents on its page /docs/. OCPP CS code is never changed.

OCPP CS runs alone, or it asks another program for its answers through a webhook
or PostgreSQL. This adapter is for OCPP CS alone, so that each answer that
Octane reads is one of OCPP CS itself.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: OCPP CS takes each station that connects, so the adapter
  only remembers the id.
- Provision an id token: nothing to do for the status Accepted. OCPP CS accepts
  each id token.
- Ask the CSMS to send a command: /api/v1/ChargePoint/{station}/{action}. OCPP
  CS sends the payload as it is, and answers when the station has answered.

OCPP CS has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of OCPP 2.1.
  OCPP CS takes the last one as a station of OCPP 1.6.
- Set the BootNotification answer.
- An id token with another status than Accepted, or with an expiry date, a group
  or an account.
- UnlockConnector of OCPP 2.0.1 for another connector than 1. OCPP CS always
  sends connector 1 of the EVSE.
- Each command that OCPP CS does not know for the version of the station, such
  as the ones of the OCPP 1.6 Security Whitepaper.

OCPP CS knows a station only after it has connected. A command before that gets
[github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a registered
station, and [github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for
another one.

## Example

Serve the control contract for OCPP CS. A program passes the Target to
control.Run. OCPP CS accepts each id token, so the contract answers 501 for a
Blocked one.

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
    "github.com/evcorehq/octaneadapters/ocppcs"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for OCPP CS. A program passes the Target to
// control.Run. OCPP CS accepts each id token, so the contract answers 501 for a
// Blocked one.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := ocppcs.New(ocppcs.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        URL:         "http://localhost:9220",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    for _, status := range []string{"Accepted", "Blocked"} {
        request := httptest.NewRequestWithContext(
            context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
            strings.NewReader(
                `{"ocppVersion":"1.6","status":"`+status+`"}`),
        )
        request.Header.Set("Authorization", "Bearer a secret token")

        answer := httptest.NewRecorder()
        handler.ServeHTTP(answer, request)
        fmt.Println(status, answer.Code)
    }
}
```

Output:

```text
Accepted 204
Blocked 501
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. Required. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each command that was still running when SendCommand returned. Required. |
| `URL` | `string` | URL is the address of OCPP CS. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs#Target) | Target does the operator steps of Octane through the REST API of OCPP CS. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/ocppcs#Target
[github.com/evcorehq/octaneadapters/control.ErrCSMSRefused]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.ErrUnknownStation]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrUnknownStation
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
