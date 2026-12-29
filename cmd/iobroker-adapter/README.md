# iobroker-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/iobroker-adapter@latest
```

Command iobroker-adapter serves the Octane control contract for ioBroker.ocpp.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- IOBROKER_URL: the address of ioBroker.simple-api. Default
  "<http://iobroker:8087>".
- IOBROKER_INSTANCE: the instance of ioBroker.ocpp. Default "ocpp.0".

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
