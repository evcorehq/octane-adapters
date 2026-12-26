# octane-adapters

[![CI](https://github.com/evcorehq/octane-adapters/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/octane-adapters/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/octane-adapters.svg)](https://pkg.go.dev/github.com/evcorehq/octane-adapters)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/octane-adapters?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`octane-adapters` holds the control adapters that let Octane test a CSMS,
and the SDK to write one.

> **Status:** unfinished, before the first release. The adapters come next.
> The API can change in any commit, so other repositories pin this module by
> commit until v1.0.0.
> [CHANGELOG.md](CHANGELOG.md) lists each change.

## Overview

[Octane](https://github.com/evcorehq/octane) tests a Central System (CSMS)
against the OCPP spec. It plays the Charging Station and reads the answers of
the CSMS on the wire. Some stories need an operator step first, such as
provisioning an id token or asking the CSMS to send a command.

A control adapter does that step. It is a small HTTP server between Octane and
the public API of one CSMS. Octane sends every adapter the same requests, the
[control contract](https://github.com/evcorehq/octane/blob/master/docs/adr/0021-control-contract.md).
So Octane needs no code for any CSMS, and no CSMS carries test-only code.

| It does | It never does |
| --- | --- |
| Holds one control adapter per CSMS | Change the code of a CSMS |
| Holds the Go SDK that serves the control contract | Judge a CSMS: Octane does that, from the messages on the wire |
| Explains how to write an adapter for another CSMS | Hold stories: they live in [Octane](https://github.com/evcorehq/octane) |

The adapter for the evcore engine lives in
[ocpp-conformance](https://github.com/evcorehq/ocpp-conformance), next to the
test rig of the engine. This repository is one piece of the same project, and
every piece can be used alone, by any project.

## What is here

| Path | What it holds |
| --- | --- |
| [control/](control/doc.go) | The SDK: a Go package that serves the control contract for any CSMS, given a CSMS-specific target |

## Requirements

- Go 1.26 or later.

## Install

```sh
go get github.com/evcorehq/octane-adapters
```

## Usage

There is no adapter to run yet. The one for CitrineOS moves here from
[ocpp-conformance](https://github.com/evcorehq/ocpp-conformance) next.

To write an adapter in Go, implement
[`control.Target`](https://pkg.go.dev/github.com/evcorehq/octane-adapters/control#Target)
for your CSMS and pass it to `control.NewHandler`. The package checks every
request against the OCPP rules, and writes every answer of the contract.

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| [github.com/evcorehq/ocpp16types](https://pkg.go.dev/github.com/evcorehq/ocpp16types) | The OCPP 1.6 types: the SDK checks every value against the spec with them |
| [github.com/evcorehq/ocpp21types](https://pkg.go.dev/github.com/evcorehq/ocpp21types) | The OCPP 2.1 types: the same check for an id token of OCPP 2.x |

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octane-adapters): the API
  reference and the runnable examples.
- [docs/](docs/README.md): design notes and architecture decision records.
- [docs/testing.md](docs/testing.md): the testing policy: the test
  levels, what a change owes, and how to run each level.
- [AGENTS.md](AGENTS.md): the commands and rules for people and coding
  agents who change this repository.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). By opening a pull request you accept
the [Contributor License Agreement](CLA.md).

## License

[MIT](LICENSE), copyright Alexis Sánchez.
