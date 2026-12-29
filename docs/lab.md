# Run the lab next to a CSMS

Some Octane stories need other parties than a station and a CSMS. The program
`lab` plays them. It works with any CSMS, and is for tests only.

| Party | What it does | Stories |
| --- | --- | --- |
| OCSP responder | Knows a valid and a revoked contract certificate, and their sub CA | OCPP 2.0.1 and 2.1, use cases C07 and M06 |
| Contract certificate provider | Signs V2G certificates of stations, and answers the certificate requests of an EV | OCPP 2.0.1 and 2.1, use cases A02, M01 and M02 |
| Log server | Takes a file over HTTP or HTTPS, with a user and a password | OCPP 2.1, use case N01 |
| VAT service | Answers like VIES of the European Commission, and knows only DE123456789 | OCPP 2.1, use case C18 |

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
  go run github.com/evcorehq/octaneadapters/cmd/lab@latest
```

The image does the same. The user of the image must be able to read the files:

```sh
docker run --publish 127.0.0.1:8110:8110 --publish 127.0.0.1:8111:8111 \
  --volume "$PWD:/certs:ro" \
  --env LAB_V2G_CA_CERT_FILE=/certs/v2g.pem \
  --env LAB_V2G_CA_KEY_FILE=/certs/v2g.key \
  --env LAB_TLS_CERT_FILE=/certs/server.pem \
  --env LAB_TLS_KEY_FILE=/certs/server.key \
  ghcr.io/evcorehq/octane-adapters/lab:latest
```

The addresses in the values must fit your network. The CSMS calls the OCSP
responder at `LAB_RESPONDER_URL`, and Octane calls the lab at `LAB_HOST` and
`LAB_TLS_HOST`.
[The program](../cmd/lab/main.go) lists every setting.

## Connect your CSMS to the provider

The provider has the HTTP API of the Hubject Plug&Charge ecosystem, as far as the
stories need it:

| Request | Answer |
| --- | --- |
| `POST /token` | An OAuth 2.0 token, for every client id and secret. The other requests need it |
| `POST /.well-known/cpo/simpleenroll` | The signed V2G certificate of a station |
| `GET /.well-known/cpo/cacerts` | The sub CA of that certificate, then the V2G root |
| `GET /v1/root/rootCerts` | The V2G root |
| `POST /v1/ccp/signedContractData` | The response for the EV: one contract for ISO 15118-2, three for ISO 15118-20 |

Set the base address of the provider to that of the lab, and the address of the
token to `/token` below it. For CitrineOS v2.1.0:

```sh
CITRINEOS_INTEGRATIONS_V2GCA='{"hubject":{"baseUrl":"http://lab:8110","tokenUrl":"http://lab:8110/token"}}'
```

EVtivity asks for the certificates below `/.well-known/est`, and for the response
for the EV at `POST /ccp/getSignedContractData`. The provider answers there too.

`POST /pool` takes the same request of an EV without a token, as `exiRequest`
and `iso15118SchemaVersion` in JSON. Codetics OCPP asks it with
`OCPP_CONTRACT_POOLS=http://lab:8110/pool`, and EV Supervision Lite with
`OCPP_ISO15118_CONTRACT_URL=http://lab:8110/pool`.

The responses for an EV are recorded messages ([lab/exi](../lab/exi/README.md)).
They are valid EXI, but no EV can use the contracts in them. The provider does
not check the signature of the EV.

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
| `ocsp-requests-location` | Where Octane reads which certificates the CSMS asked the OCSP responder about |
| `http-log-location`, `https-log-location` | The addresses of the log server, with its user and password |
