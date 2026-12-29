# iobroker

```go
import "github.com/evcorehq/octaneadapters/iobroker"
```

Package iobroker implements the Octane control contract for
[ioBroker.ocpp](https://github.com/iobroker-community-adapters/ioBroker.ocpp),
the OCPP server of ioBroker, with OCPP 1.6. It uses the REST API of ioBroker,
[ioBroker.simple-api](https://github.com/ioBroker/ioBroker.simple-api). No code
of ioBroker is copied or changed.

ioBroker.ocpp keeps each station as a set of states. A new value of a state
makes it send a command. It keeps no list of stations and no list of id tokens
for all stations: it accepts each station, and each id token as long as the
state authList of the station is empty.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: nothing to do.
- Provision an id token with the status Accepted: nothing to do.
- Ask the CSMS to send a command: a new value for one of the states below.

These commands have a state:

- ChangeAvailability.
- ChangeConfiguration, for a key that the station has reported. ioBroker.ocpp
  asks a station for its keys about three seconds after it connects.
- ClearChargingProfile, for all profiles of one connector.
- RemoteStartTransaction, with a connector and the id token "ioBroker", which
  ioBroker.ocpp always sends.
- Reset.

ioBroker.ocpp has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of OCPP 2.0.1
  or 2.1. ioBroker.ocpp has one password for all stations.
- A station id with other characters than letters, digits, "\_", "-" and ":".
  ioBroker changes some of them.
- Set the BootNotification answer.
- An id token with another status than Accepted, or with an expiry date, a group
  or a type.
- Every other command. ioBroker.ocpp sends TriggerMessage and GetConfiguration
  when a station connects, and not when an operator asks. It stops a transaction
  by its connector, and not by its number.

ioBroker does not tell if a station got a command. It writes that to its log.

## Example

Serve the control contract for ioBroker.ocpp. A program passes the Target to
control.Run. ioBroker.ocpp accepts each id token, so the contract answers 501 to
one that it must block, and sends no request to ioBroker.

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
    "github.com/evcorehq/octaneadapters/iobroker"
)

const (
    // timeout bounds each request to ioBroker.
    timeout = time.Minute
    // stateWait stays below the 10 seconds that Octane gives a control call.
    stateWait = 8 * time.Second
)

// Serve the control contract for ioBroker.ocpp. A program passes the Target to
// control.Run. ioBroker.ocpp accepts each id token, so the contract answers 501
// to one that it must block, and sends no request to ioBroker.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := iobroker.New(iobroker.Config{
        HTTPClient: client,
        URL:        "http://localhost:8087",
        Instance:   "ocpp.0",
        StateWait:  stateWait,
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/id-tokens/TAG1",
        strings.NewReader(`{"status":"Blocked"}`),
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
| `URL` | `string` | URL is the address of ioBroker.simple-api. Required. When it asks for an account, put the account in the URL, as in <http://user:password@host>. |
| `Instance` | `string` | Instance is the instance of ioBroker.ocpp, such as "ocpp.0". Required. |
| `StateWait` | `time.Duration` | StateWait is how long SendCommand waits for a state that ioBroker.ocpp creates after the station has connected. Octane gives a control call 10 seconds. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker#Target) | Target does the operator steps of Octane through the states of ioBroker. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/iobroker#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
