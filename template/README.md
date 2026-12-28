# template

```go
import "github.com/evcorehq/octane-adapters/template"
```

Package template is the start of a control adapter for your CSMS. Copy it
together with cmd/template-adapter, and follow docs/write-an-adapter.md.

It talks to a CSMS that does not exist, with a small REST API:

- PUT /stations/{id} makes a station known.
- PUT /tokens/{id} stores an id token.
- POST /stations/{id}/commands/{action} sends a command, and answers when the
  station has answered.

Each comment that starts with "Adapt" marks a place to change. The operations
that this CSMS has no API for come from
[github.com/evcorehq/octane-adapters/control.Unsupported].

## Example

Serve the control contract for your CSMS. A program passes the Target to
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

    "github.com/evcorehq/octane-adapters/control"
    "github.com/evcorehq/octane-adapters/template"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for your CSMS. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := template.New(template.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        APIURL:      "http://localhost:8080",
        APIKey:      "",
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
| `APIURL` | `string` | APIURL is the address of the API of the CSMS. Required. |
| `APIKey` | `string` | APIKey is sent as a bearer token with each request. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/template#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/template#Target) | Target does the operator steps of Octane through the API of the CSMS. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/template#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/template#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octane-adapters/template).
This package is part of [`octane-adapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[github.com/evcorehq/octane-adapters/control.Unsupported]: https://pkg.go.dev/github.com/evcorehq/octane-adapters/control#Unsupported
