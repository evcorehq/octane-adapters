# testutil

```go
import "github.com/evcorehq/octaneadapters/internal/testutil"
```

Only this module can import this package.

Package testutil has what the tests of the programs in cmd and of the adapters
share.

## Reference

| Name | What it is |
| --- | --- |
| [`CheckServesAndStops`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#CheckServesAndStops) | CheckServesAndStops runs a program with the settings. |
| [`Env`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#Env) | Env returns a getenv for the values. |
| [`NewServer`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#NewServer) | NewServer starts a server for the handler that has its connections in memory. |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#Run) | Run is the function run of a program in cmd. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil).
This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
