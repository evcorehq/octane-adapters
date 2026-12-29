# chargerocpp-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/chargerocpp-adapter@latest
```

Command chargerocpp-adapter serves the Octane control contract for the CSMS of
Charger-OCPP (Cyb0rg42/Charger-OCPP).

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- CHARGEROCPP_URL: the address of the web pages. Default
  "<http://charger-ocpp:9100>".

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
