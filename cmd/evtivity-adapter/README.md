# evtivity-adapter

```sh
go install github.com/evcorehq/octane-adapters/cmd/evtivity-adapter@latest
```

Command evtivity-adapter serves the Octane control contract for EVtivity CSMS
0.1.56.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- EVTIVITY_API_URL: the EVtivity REST API. Default "<http://api:7102>".
- EVTIVITY_EMAIL and EVTIVITY_PASSWORD: the operator to sign in as. Required.
  The operator needs all permissions.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octane-adapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
