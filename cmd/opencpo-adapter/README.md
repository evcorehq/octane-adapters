# opencpo-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/opencpo-adapter@latest
```

Command opencpo-adapter serves the Octane control contract for OpenCPO Core.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- OPENCPO_URL: the address of the REST API. Default "<http://opencpo:8000>".
- OPENCPO_API_KEY: MANAGEMENT_API_KEY of OpenCPO Core. Required.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
