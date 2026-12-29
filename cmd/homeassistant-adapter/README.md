# homeassistant-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/homeassistant-adapter@latest
```

Command homeassistant-adapter serves the Octane control contract for the OCPP
integration of Home Assistant.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- HOMEASSISTANT_URL: the address of Home Assistant. Default
  "<http://homeassistant:8123>".
- HOMEASSISTANT_TOKEN: a long-lived access token of an administrator. Required.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
