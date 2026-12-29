# evserverlite-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/evserverlite-adapter@latest
```

Command evserverlite-adapter serves the Octane control contract for EV
Supervision Lite (codetics-software/ev-server-lite).

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- EVSERVERLITE_URL: the address of the server, without /api/v1. Default
  "<http://ev-server:8080>".
- EVSERVERLITE_TENANT: the short name of the workspace, BOOTSTRAP_TENANT of the
  server. Default "codetics".
- EVSERVERLITE_EMAIL and EVSERVERLITE_PASSWORD: an administrator, such as
  BOOTSTRAP_EMAIL and BOOTSTRAP_PASSWORD of the server. Required.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
