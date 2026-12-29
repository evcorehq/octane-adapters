# csms

```go
import "github.com/evcorehq/octaneadapters/internal/csms"
```

Only this module can import this package.

Package csms has what the adapters of the CSMSs share.

## Reference

| Name | What it is |
| --- | --- |
| [`DecodeKnown`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#DecodeKnown) | DecodeKnown decodes a JSON object into target. |
| [`LogCommand`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#LogCommand) | LogCommand returns a CommandDone for an adapter: it logs the outcome of a command that outlived its control call. |
| [`Account`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#Account) | Account is what a CSMS with prepaid cards can keep about the driver of a token. |
| [`ReadAccount`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#ReadAccount) | ReadAccount returns the account of a token for the CSMS with the name. |
| [`Answer`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#Answer) | Answer is an HTTP answer of a CSMS, read to its end. |
| [`Exchange`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms#Exchange) | Exchange sends the request, and returns the answer with any status. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters/internal/csms).
This package is part of [`octaneadapters`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
