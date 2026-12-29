# control

```go
import "github.com/evcorehq/octaneadapters/control"
```

Package control serves the Octane control contract, version 1.

The control contract lets a test tool ask a Central System (CSMS) to do what an
operator does: register a station, set the BootNotification answer, provision an
id token, and send a command to a station. Octane defines the contract in its
ADR 0021, and the operations of OCPP 2.1 in its ADR 0031. The verdict of a test
never comes from this contract; it comes from the OCPP-J wire.

A control adapter is a program that serves the contract for one CSMS. Write a
[Target], the CSMS-specific part, and embed [Unsupported] in it for the
operations that your CSMS has no API for. [Run] serves the contract with that
Target. [NewHandler] returns only the [net/http.Handler], for a program with its
own server. The contract has these operations:

- Register a station: PUT /v1/stations/{stationId}, answer 204.
- Set the BootNotification answer: PUT
  /v1/stations/{stationId}/boot-notification, answer 204.
- Provision an id token: PUT /v1/id-tokens/{idTag}, answer 204.
- Ask the CSMS to send a command: POST
  /v1/stations/{stationId}/commands/{action}, answer 202.
- Limit the transaction of a station (OCPP 2.1): PUT
  /v1/stations/{stationId}/transaction-limit, answer 204.
- Provide charging profiles, or not (OCPP 2.1): PUT
  /v1/stations/{stationId}/charging-profiles, answer 204.
- Pay at a stand-alone terminal (OCPP 2.1): POST
  /v1/stations/{stationId}/payments, answer 202.
- Scan the QR code of a station (OCPP 2.1): POST
  /v1/stations/{stationId}/qr-code-scans, answer 202.

A station speaks OCPP 1.6, OCPP 2.0.1 or OCPP 2.1: ocppVersion in the request
that registers it says which. The handler checks every request against the OCPP
rules before it calls the [Target]. An id token also names its ocppVersion
(Octane ADR 0049), and the handler checks it with the types of that version:
github.com/evcorehq/ocpp16types, github.com/evcorehq/ocpp201types or
github.com/evcorehq/ocpp21types. So an id token of 37 characters is valid in
OCPP 2.1 and not in OCPP 2.0.1. An error answer has the JSON body {"error":
"\<code>", "message": "\<text>"}. A [Target] reports why it failed with the
sentinel errors of this package: [ErrUnknownStation], [ErrNotSupported],
[ErrCSMSRefused] and [ErrCSMSUnavailable]. A request body with a field the
contract does not define gets 400 invalid_request.

## Example

An adapter embeds Unsupported and writes the methods that its CSMS has an API
for. A program passes such a Target to Run.

```go
package main

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"

    "github.com/evcorehq/octaneadapters/control"
)

// myCSMS sends commands, and supports nothing else.
type myCSMS struct {
    control.Unsupported
}

// SendCommand would call the API of the CSMS here.
func (myCSMS) SendCommand(
    _ context.Context, stationID, action string, payload json.RawMessage,
) error {
    fmt.Println(stationID, action, string(payload))

    return nil
}

// An adapter embeds Unsupported and writes the methods that its CSMS has an
// API for. A program passes such a Target to Run.
func main() {
    ctx := context.Background()
    target := myCSMS{Unsupported: control.Unsupported{}}
    handler := control.NewHandler(target, "")

    for _, req := range []*http.Request{
        httptest.NewRequestWithContext(ctx, http.MethodPost,
            "/v1/stations/CP01/commands/Reset?ocppVersion=1.6",
            strings.NewReader(`{"type":"Soft"}`)),
        httptest.NewRequestWithContext(ctx, http.MethodPut,
            "/v1/id-tokens/AABBCC",
            strings.NewReader(`{"ocppVersion":"1.6","status":"Accepted"}`)),
    } {
        answer := httptest.NewRecorder()
        handler.ServeHTTP(answer, req)
        fmt.Println(answer.Code)
    }
}
```

Output:

```text
CP01 Reset {"type":"Soft"}
202
501
```

## RunOptions

| Field | Type | What it holds |
| --- | --- | --- |
| `Getenv` | `func(name string) string` | Getenv reads a setting, as [os.Getenv] does. |
| `Logger` | `*slog.Logger` | Logger gets one line for each request. It never gets a header, so the bearer token stays out of the log. |
| `Ready` | `func(address string)` | Ready is called once with the listen address, when Run listens. It may be nil. |

## Reference

| Name | What it is |
| --- | --- |
| [`InBackground`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#InBackground) | InBackground calls request and waits at most wait for its error. |
| [`NewHandler`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#NewHandler) | NewHandler returns a handler that serves the control contract, version 1, with target. |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Run) | Run serves the control contract with target until ctx ends. |
| [`BootNotification`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#BootNotification) | BootNotification is how the CSMS answers the BootNotification of one station (OCPP 1.6 section 6.4, BootNotification.conf; OCPP 2.x Part 2, BootNotificationResponse). |
| [`IDToken`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#IDToken) | IDToken is how the CSMS answers an Authorize for one id token (OCPP 1.6 section 7.27, IdTagInfo; OCPP 2.x Part 2, IdTokenInfoType). |
| [`PasswordMaker`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#PasswordMaker) | PasswordMaker is a Target for a CSMS that makes the password of a station itself. |
| [`QRCode`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#QRCode) | QRCode is the scan of the QR code of an EVSE by a driver (OCPP 2.1 use case C25). |
| [`RunOptions`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#RunOptions) | RunOptions is what Run needs from the program around it. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Station) | Station is what the CSMS learns about a station when the station is registered. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target) | Target is the CSMS-specific part of a control adapter. |
| [`Unsupported`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Unsupported) | Unsupported is a Target that supports nothing: each method returns ErrNotSupported, and Octane then skips the stories that need the operation. |
| [`Version16`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Version16) | The OCPP versions of the contract. |
| [`Version201`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Version201) | The OCPP versions of the contract. |
| [`Version21`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Version21) | The OCPP versions of the contract. |
| [`QRCodeFaultWrongTOTP`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#QRCodeFaultWrongTOTP) | QRCodeFaultWrongTOTP is a wrong one-time password. |
| [`QRCodeFaultNoStation`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#QRCodeFaultNoStation) | QRCodeFaultNoStation is a code without the id of the station. |
| [`ErrUnknownStation`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrUnknownStation) | ErrUnknownStation means the CSMS does not know the station. |
| [`ErrNotSupported`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported) | ErrNotSupported means the adapter cannot do the operation for this CSMS. |
| [`ErrCSMSRefused`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused) | ErrCSMSRefused means the CSMS refused the operator request. |
| [`ErrCSMSUnavailable`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSUnavailable) | ErrCSMSUnavailable means the adapter cannot reach the CSMS. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[ErrCSMSRefused]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSRefused
[ErrCSMSUnavailable]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSUnavailable
[ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[ErrUnknownStation]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrUnknownStation
[NewHandler]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#NewHandler
[Run]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Run
[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
[Unsupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Unsupported
[net/http.Handler]: https://pkg.go.dev/net/http#Handler
[os.Getenv]: https://pkg.go.dev/os#Getenv
