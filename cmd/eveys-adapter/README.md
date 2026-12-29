# eveys-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/eveys-adapter@latest
```

Command eveys-adapter serves the Octane control contract for the gateway of
Eveys (eveys-mobility/OCPP). It is the backend of the gateway too, which decides
about stations and id tokens.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- EVEYS_URL: the address of the REST API of the gateway. Default
  "<http://eveys:8080>".
- EVEYS_TOKEN: one of the tokens in EVEYS_OCPP_REST_INBOUND_TOKENS of the
  gateway. Required.
- EVEYS_BACKEND_LISTEN_ADDRESS: the address of the backend. Default ":8101".
  EVEYS_OCPP_BACKEND_BASE_URL of the gateway is this address with the path
  /api/eveys.
- EVEYS_BACKEND_TOKEN: the value of EVEYS_OCPP_BACKEND_TOKEN of the gateway.
  Required.

It keeps the stations and the id tokens in memory: after a restart, the operator
steps must run again.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
