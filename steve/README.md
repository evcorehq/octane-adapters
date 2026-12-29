# steve

```go
import "github.com/evcorehq/octaneadapters/steve"
```

Package steve implements the Octane control contract for SteVe 3.15.0, with OCPP
1.6 only. It uses the REST API of SteVe, and its web pages for what the API
lacks. SteVe code is never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: the form of the page /manager/chargepoints, with the
  registration status Accepted, the security profile and the password. The form
  replaces the address and the notes of a known station.
- Provision an id token: GET, POST, PUT, PATCH and DELETE /api/v1/ocppTags. A
  Blocked tag may have no transaction, each other one may have one. An Invalid
  tag is deleted, and SteVe deletes its transactions too. A group is the parent
  tag, which [Target] makes when it is absent.
- Ask the CSMS to send a command: POST /api/v1/operations/{action}. SteVe sends
  stored charging profiles only, so the adapter stores the one of the request
  first, with the form of the page /manager/chargingProfiles/add. It finds the
  certificate of DeleteCertificate on the page /manager/certificates/installed.

SteVe changes some requests, and a story reads the result on the wire:

- A charging profile has the number of SteVe as its chargingProfileId, and its
  times have no seconds. A TxProfile has no validity. Another profile is valid
  one minute before its schedule starts.
- SendLocalList of type Full has all tags of SteVe, or none.
- UpdateFirmware and SignedUpdateFirmware that start at once start after 5
  seconds, because SteVe takes only a date in the future.

SteVe learns the serial number and the CPO name of a station from the station
only, so the adapter ignores the ones of a registration. SteVe compares them
with the client certificate, unless its setting octt-quirks-enabled is on.

SteVe numbers some requests itself: the reservationId of ReserveNow, and the
requestId of GetLog and SignedUpdateFirmware. It sends its own number in place
of the one of the request. A story reads the number on the wire.

SteVe has no API for these steps, so they get
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]:

- Set the BootNotification answer. SteVe has one interval for all stations.
- A password that is not text of printable ASCII characters.
- An id token with other characters than letters, digits and .:\_#-, and an
  Expired one with a date.
- CertificateSigned. SteVe sends it after a SignCertificate.
- ReserveNow with an expiryDate that is over.

SteVe stores the id token of each StartTransaction, also an unknown one. It
answers Invalid for that token the first time, and Blocked after that. So start
each run of the stories with an empty database, as rig/steve does.

## Example

Serve the control contract for SteVe. A program passes the Target to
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
    "github.com/evcorehq/octaneadapters/steve"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// Serve the control contract for SteVe. A program passes the Target to
// control.Run. This CSMS has no API to scan a QR code, so the contract answers
// 501 there and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := steve.New(steve.Config{
        HTTPClient:  client,
        CommandDone: func(_, _ string, _ error) {},
        URL:         "http://localhost:8180/steve",
        User:        "admin",
        Password:    "a password",
        APIPassword: "another password",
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
| `URL` | `string` | URL is the address of SteVe with its context path, such as <http://localhost:8180/steve>. |
| `User` | `string` | User and Password sign in to the web pages: auth.user and auth.password of SteVe. |
| `Password` | `string` |  |
| `APIPassword` | `string` | APIPassword is the password of User for the REST API: webapi.value of SteVe. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve#Target) | Target does the operator steps of Octane in SteVe. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve#ErrConfig) | ErrConfig means that a Config is not valid. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/steve#Target
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
