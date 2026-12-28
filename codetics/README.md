# codetics

```go
import "github.com/evcorehq/octane-adapters/codetics"
```

Package codetics implements the Octane control contract for Codetics OCPP 1.0.0,
through its public HTTP API only. Codetics OCPP code is never changed.

[Target] implements [github.com/evcorehq/octane-adapters/control.Target]:

- Register a station: PATCH /api/v1/stations/{id}, or POST /api/v1/stations when
  it is absent, with its OCPP version and its security profile. PUT
  /api/v1/stations/{id}/password sets the password, and clears it when the
  request has none. A station whose settings a command changed gets DELETE
  /api/v1/stations/{id} first, because the CSMS keeps those settings.
- Set the BootNotification answer: the member boot_policy of PATCH
  /api/v1/stations/{id}.
- Provision an id token: PUT /api/v1/id-tokens. In the account of a driver, the
  balance is the prepaid balance of the token, and the tariff goes to PUT
  /api/v1/tariffs/{id} first.
- Ask the CSMS to send a command: POST /api/v1/stations/{id}/ocpp/{action},
  which takes the payload of the spec.
- Limit the transaction: PUT /api/v1/transactions/{id}/limits for the running
  transaction, or PUT /api/v1/stations/{id}/transaction-limits for the next one.

Codetics OCPP has one way to show the cost for each station. Config.CostMode
sets it, because the contract has no field for it.

Codetics OCPP has no API for these steps, so they get
[github.com/evcorehq/octane-adapters/control.ErrNotSupported]:

- The interval of the BootNotification answer, and whether an EV gets a charging
  profile for its needs. Both are settings of the whole CSMS.
- The serial number and the organizationName of a client certificate. The CSMS
  learns the first one from the BootNotification, and the second one is a
  setting of the whole CSMS.
- An id token with another status than Accepted, Blocked, Expired or Invalid,
  and the energy transfer modes of a driver.
- A payment, at a terminal or with a QR code. The CSMS leaves the payment page
  to the company that uses it.

## Example

Serve the control contract for Codetics OCPP. A program passes the Target to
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

    "github.com/evcorehq/octane-adapters/codetics"
    "github.com/evcorehq/octane-adapters/control"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for Codetics OCPP. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := codetics.New(codetics.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        APIURL:      "http://codetics:8080",
        APIToken:    "",
        CostMode:    "Central",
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
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. Required. |
| `CommandDone` | `func(stationID, action string, err error)` | CommandDone gets the outcome of each command that was still running when SendCommand returned. Required. |
| `APIURL` | `string` | APIURL is the address of the HTTP API, without /api/v1. Required. |
| `APIToken` | `string` | APIToken is API_TOKEN of the CSMS. Empty: the API needs no token. |
| `CostMode` | `string` | CostMode is how each station shows the cost: None, Central or Local. Empty: the CSMS decides. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics#Target) | Target does the operator steps of Octane through the API of Codetics OCPP. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics).
This package is part of [`octane-adapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octane-adapters/codetics#Target
[github.com/evcorehq/octane-adapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octane-adapters/control#ErrNotSupported
[github.com/evcorehq/octane-adapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octane-adapters/control#Target
