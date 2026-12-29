# savekar-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/savekar-adapter@latest
```

Command savekar-adapter serves the Octane control contract for the CSMS of
Savekar EV.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- SAVEKAR_URL: the address of the REST API. Default "<http://savekar:3000>".
- SAVEKAR_EMAIL and SAVEKAR_PASSWORD: the account of an operator. Required.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
