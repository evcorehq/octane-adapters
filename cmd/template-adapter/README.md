# template-adapter

```sh
go install github.com/evcorehq/octane-adapters/cmd/template-adapter@latest
```

Command template-adapter is the start of a control adapter program. Copy it
together with package template, and follow docs/write-an-adapter.md.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- CSMS_API_URL: the address of the API of the CSMS. Required.
- CSMS_API_KEY: the key of that API.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octane-adapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
