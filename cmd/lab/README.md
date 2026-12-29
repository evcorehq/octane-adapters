# lab

```sh
go install github.com/evcorehq/octaneadapters/cmd/lab@latest
```

Command lab runs the parties that some Octane stories need next to the CSMS: a
contract certificate provider, the OCSP responder of its certificates, a log
server, and a service that checks VAT numbers, over HTTP and HTTPS (package
lab).

It reads its settings from the environment:

- LAB_LISTEN_ADDRESS: the address of the contract certificate provider (POST
  /token and what its documentation lists), of the OCSP responder (POST /ocsp,
  GET /ocsp/requests), of the log server (/logs/), of the check of VAT numbers
  and of the values (GET /values.json). Default ":8110".
- LAB_TLS_LISTEN_ADDRESS: the address of the log server with TLS. Default
  ":8111".
- LAB_RESPONDER_URL: the address of the OCSP responder for the CSMS. Default
  "<http://localhost:8110/ocsp>".
- LAB_HOST, LAB_TLS_HOST: the host and port of the lab for the stations, which
  run in Octane. Default "localhost:8110" and "localhost:8111".
- LAB_V2G_CA_CERT_FILE, LAB_V2G_CA_KEY_FILE: the V2G root of the contract
  certificates, in PEM. Required.
- LAB_TLS_CERT_FILE, LAB_TLS_KEY_FILE: the certificate of the log server, in
  PEM. Required.

GET /values.json returns the values of the run, for the flag --values-file of
Octane. The program stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
