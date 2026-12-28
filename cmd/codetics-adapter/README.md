# codetics-adapter

```sh
go install github.com/evcorehq/octane-adapters/cmd/codetics-adapter@latest
```

Command codetics-adapter serves the Octane control contract for Codetics OCPP
1.0.0.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- CODETICS_API_URL: the address of the HTTP API, without /api/v1. Default
  "<http://codetics:8080>".
- CODETICS_API_TOKEN: API_TOKEN of the CSMS. Default empty: no token.
- CODETICS_COST_MODE: how each station shows the cost: None, Central or Local.
  Default empty: the CSMS decides.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octane-adapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
