# steve-adapter

```sh
go install github.com/evcorehq/octane-adapters/cmd/steve-adapter@latest
```

Command steve-adapter serves the Octane control contract for SteVe 3.15.0.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the control contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- STEVE_URL: SteVe with its context path. Default "<http://steve:8180/steve>".
- STEVE_USER and STEVE_PASSWORD: the user of the web pages, auth.user and
  auth.password of SteVe. STEVE_USER is "admin" by default.
- STEVE_API_PASSWORD: the password of that user for the REST API, webapi.value
  of SteVe.

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octane-adapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
