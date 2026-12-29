# chargerocpp

```go
import "github.com/evcorehq/octaneadapters/chargerocpp"
```

Package chargerocpp implements the Octane control contract for the CSMS of
Charger-OCPP (Cyb0rg42/Charger-OCPP), with OCPP 1.6. It uses the API that the
web pages of the CSMS use. The code of Charger-OCPP is never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: nothing to send, because the CSMS takes each station. The
  adapter only remembers the id.
- Set the BootNotification answer: nothing to do for the status Accepted, which
  is the only answer of the CSMS.
- Provision an id token: an Accepted or Blocked id token becomes an RFID card,
  with POST /api/rfid-upload and PUT /api/rfid/{id}. For the status Invalid the
  adapter deletes the card, because the CSMS answers Invalid for each id token
  without one.
- Ask the CSMS to send a command: POST /api/command/{station}/{command}. The
  CSMS answers when the station has answered, or after 10 seconds.

The CSMS can send nine commands: ChangeAvailability, ChangeConfiguration,
ClearCache, GetConfiguration, RemoteStartTransaction, RemoteStopTransaction,
Reset, TriggerMessage and UnlockConnector.

The CSMS has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of another OCPP
  version than 1.6.
- The BootNotification answers Pending and Rejected, and an interval. The CSMS
  has one heartbeat interval for all stations.
- The id token status Expired, an expiry date and a group.
- Each other command, and a charging profile in RemoteStartTransaction.

The CSMS knows a station only while it is connected. A command at another time
gets [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a
registered station, and
[github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for another one.

## Example

Serve the control contract for Charger-OCPP. A program passes the Target to
control.Run. The CSMS has no id tokens that expire, so the contract answers 501
for an Expired one, and sends nothing to the CSMS.

```go
package main

import (
    "context"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"
    "time"

    "github.com/evcorehq/octaneadapters/chargerocpp"
    "github.com/evcorehq/octaneadapters/control"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for Charger-OCPP. A program passes the Target to
// control.Run. The CSMS has no id tokens that expire, so the contract answers
// 501 for an Expired one, and sends nothing to the CSMS.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := chargerocpp.New(chargerocpp.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        URL:         "http://localhost:9100",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/id-tokens/AABBCC",
        strings.NewReader(`{"status":"Expired"}`),
    )
    request.Header.Set("Authorization", "Bearer a secret token")

    answer := httptest.NewRecorder()
    handler.ServeHTTP(answer, request)
    fmt.Println(answer.Code)
}
```

Output:

```text
501
```

## Config

| Field | Type | What it holds |
| --- | --- | --- |
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. Required. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each command that was still running when SendCommand returned. Required. |
| `URL` | `string` | URL is the address of Charger-OCPP. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp#Target) | Target does the operator steps of Octane through the API of Charger-OCPP. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/chargerocpp#Target
[github.com/evcorehq/octaneadapters/control.ErrCSMSRefused]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.ErrUnknownStation]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrUnknownStation
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
