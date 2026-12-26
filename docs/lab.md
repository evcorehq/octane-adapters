# Run the lab next to a CSMS

Some Octane stories need other parties than a station and a CSMS. The program
`lab` plays them. It works with any CSMS, and is for tests only.

| Party | What it does | Stories |
| --- | --- | --- |
| OCSP responder | Knows a valid and a revoked contract certificate, and their sub CA | OCPP 2.1, use cases C07 and M06 |
| Log server | Takes a file over HTTP or HTTPS, with a user and a password | OCPP 2.1, use case N01 |

## Start it

The lab needs two certificates, in PEM:

- A V2G root with its private key. The lab signs its contract certificates below
  this root, so your CSMS must trust it.
- A server certificate with its private key, for the log server with HTTPS.
  Octane must trust its CA: give it with `--csms-ca-file`.

[make-certificates.sh](../rig/make-certificates.sh) shows how to make the server
certificate with OpenSSL.

```sh
LAB_V2G_CA_CERT_FILE=v2g.pem LAB_V2G_CA_KEY_FILE=v2g.key \
LAB_TLS_CERT_FILE=server.pem LAB_TLS_KEY_FILE=server.key \
  go run github.com/evcorehq/octane-adapters/cmd/lab@main
```

The addresses in the values must fit your network. The CSMS calls the OCSP
responder at `LAB_RESPONDER_URL`, and Octane calls the log server at
`LAB_LOG_HOST` and `LAB_TLS_LOG_HOST`.
[The program](../cmd/lab/main.go) lists every setting.

## Give its values to Octane

Each start makes new certificates and a new password. Fetch the values after the
start:

```sh
curl --fail --output values.json http://localhost:8110/values.json
octane run --values-file values.json ...
```

| Value | What it is |
| --- | --- |
| `contract-hash-data`, `revoked-contract-hash-data` | The hash data of a contract certificate and its sub CA (`OCSPRequestDataType`) |
| `sub-ca-hash-data` | The hash data of the sub CA |
| `contract-certificate-chain` | The valid contract certificate and its sub CA, in PEM |
| `http-log-location`, `https-log-location` | The addresses of the log server, with its user and password |
