# savekar

```go
import "github.com/evcorehq/octaneadapters/savekar"
```

Package savekar implements the Octane control contract for the CSMS of [Savekar
EV](https://github.com/savekar-ev), with OCPP 1.6. It uses the REST API of its
backend with the account of an operator. No code of the CSMS is copied or
changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: /api/chargers. Each charger needs a charging station,
  which is a site there, so the first call creates one for Octane.
- Provision an id token: /api/rfid. An id token is active, which the CSMS
  answers with Accepted, or not active, which it answers with Invalid.
- Ask the CSMS to send a command: /api/ocpp has one call for each of
  ChangeConfiguration, GetConfiguration, RemoteStartTransaction,
  RemoteStopTransaction, Reset, TriggerMessage and UnlockConnector.

The CSMS has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of OCPP 2.0.1
  or 2.1.
- A station id that is a number. The CSMS takes a number in the address of the
  WebSocket for its own number of a charger.
- Set the BootNotification answer.
- An id token with an expiry date, a group or a type, or with another status
  than Accepted and Invalid.
- Every other command, and a field that the call for the command does not take,
  such as the charging profile of RemoteStartTransaction.

The CSMS takes OCPP 1.6 on port 9220, and its REST API is on port 3000. It loses
a message that arrives in the first milliseconds of a connection, so a
BootNotification that Octane sends at once often gets no answer. The adapter
cannot change that.

## Example

Serve the control contract for the CSMS. A program passes the Target to
control.Run. The CSMS has only OCPP 1.6, so the contract answers 501 to a
station of OCPP 2.0.1 and sends no request to it.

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
    "github.com/evcorehq/octaneadapters/savekar"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for the CSMS. A program passes the Target to
// control.Run. The CSMS has only OCPP 1.6, so the contract answers 501 to a
// station of OCPP 2.0.1 and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := savekar.New(savekar.Config{
        HTTPClient: client,
        URL:        "http://localhost:3000",
        Email:      "operator@example.com",
        Password:   "the password of the operator",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/stations/CS001",
        strings.NewReader(`{"ocppVersion":"2.0.1"}`),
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
| `URL` | `string` | URL is the address of the REST API of the CSMS. Required. |
| `Email` | `string` | Email is the address of the operator's account. Required. |
| `Password` | `string` | Password is the password of the operator's account. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar#Target) | Target does the operator steps of Octane through the API of the CSMS. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/savekar#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
