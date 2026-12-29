# dallmann-adapter

```sh
go install github.com/evcorehq/octaneadapters/cmd/dallmann-adapter@latest
```

Command dallmann-adapter serves the Octane control contract for OCPP.Core 1.10.0
of dallmann consulting.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- DALLMANN_SERVER_URL: OCPP.Core.Server. Default "<http://ocpp-core:8081>".
- DALLMANN_API_KEY: ApiKey of OCPP.Core.Server.
- DALLMANN_MANAGEMENT_URL: OCPP.Core.Management. Default
  "<http://ocpp-core:8082>".
- DALLMANN_USER and DALLMANN_PASSWORD: an administrator of the management.
  DALLMANN_USER is "admin" by default.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
