# nanocsms

```go
import "github.com/evcorehq/octaneadapters/nanocsms"
```

Package nanocsms implements the Octane control contract for nano-csms
(starepravo/nano-csms), with OCPP 1.6. It uses the API that the web page of
nano-csms uses. The code of nano-csms is never changed.

nano-csms is a server for one charger at home. It takes each station that
connects, and accepts each id token.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: nothing to send, because nano-csms takes each station. The
  adapter only remembers the id.
- Set the BootNotification answer: nothing to do for the status Accepted, which
  is the only answer of nano-csms.
- Provision an id token: nothing to do for the status Accepted.
- Ask the CSMS to send a command: POST /api/call. nano-csms checks the payload
  against the JSON schema of OCPP 1.6, sends it as it is, and answers when the
  station has answered.

nano-csms has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- A station with a password or a security profile, and a station of another OCPP
  version than 1.6.
- The BootNotification answers Pending and Rejected, and an interval.
- An id token with another status than Accepted, or with an expiry date, a
  group, a type or an account.
- The commands of the OCPP 1.6 Security Whitepaper.

nano-csms knows a station only after it has connected. A command before that
gets [github.com/evcorehq/octaneadapters/control.ErrCSMSRefused] for a
registered station, and
[github.com/evcorehq/octaneadapters/control.ErrUnknownStation] for another one.

## Example

Serve the control contract for nano-csms. A program passes the Target to
control.Run. nano-csms accepts each id token, so the contract answers 501 for a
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
    "github.com/evcorehq/octaneadapters/nanocsms"
)

// timeout bounds each request to the CSMS.
const timeout = time.Minute

// Serve the control contract for nano-csms. A program passes the Target to
// control.Run. nano-csms accepts each id token, so the contract answers 501 for
// a Blocked one.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := nanocsms.New(nanocsms.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        URL:         "http://localhost:8080",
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
| `URL` | `string` | URL is the address of nano-csms. Required. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms#Target) | Target does the operator steps of Octane through the API of nano-csms. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/nanocsms#Target
[github.com/evcorehq/octaneadapters/control.ErrCSMSRefused]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.ErrUnknownStation]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrUnknownStation
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
