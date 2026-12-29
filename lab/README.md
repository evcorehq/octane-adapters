# lab

```go
import "github.com/evcorehq/octaneadapters/lab"
```

Package lab plays the parties that a CSMS or a station talks to in some Octane
stories, next to each other:

- The e-mobility service provider of ISO 15118. [NewContracts] makes two
  contract certificates below a V2G root, one valid and one revoked.
  [Contracts.Responder] is their OCSP responder (use cases C07 and M06 of OCPP
  2.x), and [Contracts.Requests] tells what it was asked.
- The contract certificate provider. [Contracts.Provider] has the HTTP API that
  a CSMS calls for the certificates of ISO 15118 (use cases A02, M01 and M02 of
  OCPP 2.x).
- A log server. [NewLogServer] takes the files that a station uploads, only with
  the user and the password that it expects (use case N01).
- The service that checks VAT numbers. [VATNumbers] answers like VIES of the
  European Commission (use case C18 of OCPP 2.1).

[Contracts.Values] and [LogValues] give Octane the values that change with each
run: Octane takes them with its flag --values-file.

It protects nothing, and is for tests only.

## Example

A station uploads a log file. The server takes it only with the user and the
password that it expects.

```go
server := lab.NewLogServer(url.UserPassword("station", "a password"))

upload := func(password string) int {
    request := httptest.NewRequestWithContext(
        context.Background(), http.MethodPut, "/logs/cs001.log",
        strings.NewReader("the log of the station"),
    )
    request.SetBasicAuth("station", password)

    answer := httptest.NewRecorder()
    server.ServeHTTP(answer, request)

    return answer.Code
}

fmt.Println(upload("wrong"))
fmt.Println(upload("a password"))
```

Output:

```text
401
201
```

## Reference

| Name | What it is |
| --- | --- |
| [`LogValues`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#LogValues) | LogValues returns the values of the log servers for the stories, by name: the locations with the user, for HTTP and for HTTPS. |
| [`NewLogServer`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#NewLogServer) | NewLogServer returns a server that takes the files that a station uploads with HTTP POST or PUT (N01.FR.26). |
| [`VATNumbers`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#VATNumbers) | VATNumbers returns a server that answers POST VATPath like VIES. |
| [`Contracts`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#Contracts) | Contracts holds the contract certificates of a run, and the CAs of the parties around them. |
| [`NewContracts`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#NewContracts) | NewContracts makes a sub CA below the V2G root in the two PEM files, and the contract certificates below that sub CA. |
| [`HashData`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#HashData) | HashData is OCSPRequestDataType of OCPP 2.x (Part 2): what an OCSP responder needs to know a certificate. |
| [`OCSPRequest`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#OCSPRequest) | OCSPRequest is what a CSMS asked the OCSP responder about: one certificate, with the names of OCSPRequestDataType (OCPP 2.x Part 2). |
| [`ValidEMAID`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#ValidEMAID) | ValidEMAID is the one of the contract that is valid. |
| [`RevokedEMAID`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#RevokedEMAID) | RevokedEMAID is the one of the contract that is revoked. |
| [`PoolPath`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#PoolPath) | PoolPath is the path of a contract certificate pool, as Codetics OCPP asks one. |
| [`VATPath`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#VATPath) | VATPath is the path of VIES, the service of the European Commission that checks VAT numbers. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab).
This package is part of [`octaneadapters`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Contracts.Provider]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#Contracts.Provider
[Contracts.Requests]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#Contracts.Requests
[Contracts.Responder]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#Contracts.Responder
[Contracts.Values]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#Contracts.Values
[LogValues]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#LogValues
[NewContracts]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#NewContracts
[NewLogServer]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#NewLogServer
[VATNumbers]: https://pkg.go.dev/github.com/evcorehq/octaneadapters/lab#VATNumbers
