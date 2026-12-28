# citrineos-adapter

```sh
go install github.com/evcorehq/octane-adapters/cmd/citrineos-adapter@latest
```

Command citrineos-adapter serves the Octane control contract for CitrineOS
v2.1.0.

It reads its settings from the environment:

- CONTROL_LISTEN_ADDRESS: the address of the contract. Default ":8100".
- CONTROL_TOKEN: the bearer token that callers must send. Default empty: no
  token.
- CITRINEOS_API_URL: the CitrineOS REST API. Default "<http://citrine:8080>".
- CITRINEOS_GRAPHQL_URL: the CitrineOS GraphQL API. Default
  "<http://graphql-engine:8080/v1/graphql>".
- CITRINEOS_GRAPHQL_ADMIN_SECRET: the Hasura admin secret. Default empty: none.
- CITRINEOS_TENANT_ID: the CitrineOS tenant. Default "1".

It logs one line per request with log/slog, and stops on SIGINT or SIGTERM.

This package is part of [`octane-adapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
