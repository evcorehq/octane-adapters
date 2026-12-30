# testutil

```go
import "github.com/evcorehq/octaneadapters/internal/testutil"
```

Only this module can import this package.

Package testutil has what the tests of the adapters and their programs share.

## Reference

| Name | What it is |
| --- | --- |
| [`CheckServesAndStops`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#CheckServesAndStops) | CheckServesAndStops runs a program with the settings. |
| [`Client`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#Client) | Client returns a client that gives each request to handler in memory. |
| [`Env`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#Env) | Env returns a getenv for the values. |
| [`Run`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#Run) | Run is the function run of a program in cmd. |
| [`CSMSURL`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil#CSMSURL) | CSMSURL is a base address for a client of Client. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/testutil).
This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
