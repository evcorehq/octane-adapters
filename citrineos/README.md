# citrineos

```go
import "github.com/evcorehq/octaneadapters/citrineos"
```

Package citrineos implements the Octane control contract for CitrineOS v2.1.0,
through CitrineOS's public APIs only. CitrineOS code is never changed.

[Target] implements [github.com/evcorehq/octaneadapters/control.Target]:

- Register a station: GraphQL ChargingStations, read by ocppConnectionName,
  insert when absent, with the protocol of its OCPP version. A basicAuthPassword
  goes to REST POST /commands/setStationPassword with setOnCharger true, and a
  serialNumber to chargePointSerialNumber. The organizationName of an OCPP 2.x
  station goes to REST PUT /commands/provisionStationVariables. A station with a
  security profile gets a row in GraphQL Evses with a connector.
- Set the BootNotification answer: REST PUT
  /commands/bootConfig?tenantId=&ocppConnectionName=.
- Provision an id token: GraphQL Authorizations, read by idToken, then insert or
  update.
- Ask the CSMS to send a command: REST POST
  /ocpp/\<version>/\<module>/\<action>?identifier=&tenantId=, with the OCPP
  version that the station was registered with. When an OCPP 1.6 station accepts
  a new AuthorizationKey, which GraphQL ChangeConfigurations shows, the password
  goes to setStationPassword.
- The account of a driver: the prepaid balance of an Authorization.
- Pay at a terminal: an Authorization of the type DirectPayment, then
  RequestStartTransaction with the limit. A QR code goes to REST POST
  /evdriver/webpayment/initiate first, which checks its one-time password.
- Limit the transaction: the member transactionLimit of the running transaction.
  Before a transaction starts, only its cost: the prepaid balance of the token
  that was provisioned last.

The REST API needs a bearer token. CitrineOS v2.1.0 in its default auth mode,
localDev, mints one at POST /dev/token; [Target] asks for a token with the admin
role and caches it. The GraphQL API is the Hasura engine that ships with
CitrineOS, the same data API the CitrineOS operator UI uses.

CitrineOS v2.1.0 has no OCPP 1.6 REST endpoint for ReserveNow and
CancelReservation. [Target.SendCommand] returns
[github.com/evcorehq/octaneadapters/control.ErrNotSupported] for them, so the
control contract answers 501 not_supported. The same holds for a charging
profile for the needs of an EV, for the tariff of a driver, for a driver who may
not use bidirectional charging, and for a limit of the energy or the time before
the transaction starts. A transport error (connection refused, timeout) is
[github.com/evcorehq/octaneadapters/control.ErrCSMSUnavailable].

## Example

Serve the control contract for CitrineOS. A program passes the Target to
control.Run. This CSMS has no API for the charging profiles of a station that
asks for them, so the contract answers 501 there and sends no request to it.

```go
package main

import (
    "context"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"
    "time"

    "github.com/evcorehq/octaneadapters/citrineos"
    "github.com/evcorehq/octaneadapters/control"
)

// timeout bounds each request to the API of the CSMS.
const timeout = time.Minute

// tenant is the default tenant of CitrineOS.
const tenant = 1

// Serve the control contract for CitrineOS. A program passes the Target to
// control.Run. This CSMS has no API for the charging profiles of a station that
// asks for them, so the contract answers 501 there and sends no request to it.
func main() {
    client := new(http.Client)
    client.Timeout = timeout

    target, err := citrineos.New(citrineos.Config{
        HTTPClient:         client,
        Now:                time.Now,
        APIURL:             "http://citrine:8080",
        GraphQLURL:         "http://graphql-engine:8080/v1/graphql",
        GraphQLAdminSecret: "",
        TenantID:           tenant,
    })
    if err != nil {
        fmt.Println(err)

        return
    }

    handler := control.NewHandler(target, "a secret token")

    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut,
        "/v1/stations/CS001/charging-profiles",
        strings.NewReader(`{"provide":true}`),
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
| `HTTPClient` | `*http.Client` | HTTPClient sends the requests. nil means [http.DefaultClient]. |
| `Now` | `func() time.Time` | Now returns the current time, for the createdAt and updatedAt columns. nil means [time.Now]. |
| `APIURL` | `string` | APIURL is the base URL of the CitrineOS REST API, for example <http://citrine:8080>. |
| `GraphQLURL` | `string` | GraphQLURL is the URL of the CitrineOS GraphQL API, for example <http://graphql-engine:8080/v1/graphql>. |
| `GraphQLAdminSecret` | `string` | GraphQLAdminSecret is sent as the x-hasura-admin-secret header when it is not empty. |
| `TenantID` | `int` | TenantID is the CitrineOS tenant of the stations and tokens. CitrineOS's default tenant is 1. |

## Reference

| Name | What it is |
| --- | --- |
| [`Config`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#Config) | Config is the configuration of a Target. |
| [`Target`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#Target) | Target implements control.Target for CitrineOS v2.1.0. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#New) | New returns a Target for cfg. |
| [`ErrConfig`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#ErrConfig) | ErrConfig means a Config field is missing or wrong. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Target.SendCommand]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#Target.SendCommand
[Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/citrineos#Target
[github.com/evcorehq/octaneadapters/control.ErrCSMSUnavailable]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrCSMSUnavailable
[github.com/evcorehq/octaneadapters/control.ErrNotSupported]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#ErrNotSupported
[github.com/evcorehq/octaneadapters/control.Target]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Target
[http.DefaultClient]: https://pkg.go.dev/net/http#DefaultClient
[time.Now]: https://pkg.go.dev/time#Now
