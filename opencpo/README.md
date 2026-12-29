# opencpo

```go
import "github.com/evcorehq/octaneadapters/opencpo"
```

Package opencpo implements the Octane control contract for OpenCPO Core, the
OCPP server of OpenCPO, with OCPP 1.6. It uses the REST API of OpenCPO Core with
the management key. OpenCPO Core code is never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: /api/v1/chargers. OpenCPO Core accepts the
  BootNotification of each station.
- Provision an id token: /api/v1/auth for the status, and /api/v1/tokens for the
  time it expires. An Expired token without a date gets one in the past. An
  Invalid token is revoked.
- Ask the CSMS to send a command: /api/v1/chargers/{station}/command, which
  sends each action with the payload as it is.

OpenCPO Core has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of OCPP 2.1.
- Set the BootNotification answer.
- An id token of OCPP 2.x. OpenCPO Core reads those from a table that only an
  OCPI partner can fill.
- An id token with a group or an account, or with another status than Accepted,
  Blocked, Expired and Invalid.
- A command to a station of OCPP 2.0.1. OpenCPO Core sends commands to stations
  of OCPP 1.6 only.

OpenCPO Core takes OCPP 1.6 on port 9100, and OCPP 2.0.1 on port 9201. It
refuses more than 120 requests per minute with the HTTP status 429. For a run of
many stories, set a higher RATE_LIMIT_DEFAULT in its environment.

## Example

Serve the control contract for OpenCPO Core. A program passes the Target to
control.Run. OpenCPO Core has no OCPP 2.1, so the contract answers 501 there and
sends no request to it.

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
    "github.com/evcorehq/octaneadapters/opencpo"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for OpenCPO Core. A program passes the Target to
// control.Run. OpenCPO Core has no OCPP 2.1, so the contract answers 501 there
// and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := opencpo.New(opencpo.Config{
        HTTPClient: client,
        URL:        "http://localhost:8000",
        APIKey:     "a management key",
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/v1/stations/CS001",
        strings.NewReader(`{"ocppVersion":"2.1"}`),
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
| `URL` | `string` | URL is the address of the REST API of OpenCPO Core. Required. |
| `APIKey` | `string` | APIKey is MANAGEMENT_API_KEY of OpenCPO Core. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo#Target) | Target does the operator steps of Octane through the API of OpenCPO Core. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/opencpo#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
