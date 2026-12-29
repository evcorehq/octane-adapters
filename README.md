# octaneadapters

[![CI](https://github.com/evcorehq/octaneadapters/actions/workflows/ci.yml/badge.svg)](https://github.com/evcorehq/octaneadapters/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/evcorehq/octaneadapters.svg)](https://pkg.go.dev/github.com/evcorehq/octaneadapters)
[![Go version](https://img.shields.io/github/go-mod/go-version/evcorehq/octaneadapters?logo=go)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

`octaneadapters` holds the control adapters that let Octane test a CSMS,
and the SDK to write one.

> **Status:** v0.4.0. It has adapters for CitrineOS, Codetics OCPP, EVtivity and
> SteVe, and the `lab` for the stories that need more than a CSMS. The Go API can
> change in any minor release until v1.0.0.
> [CHANGELOG.md](CHANGELOG.md) lists each change.

## Overview

[Octane](https://github.com/evcorehq/octane) tests a Central System (CSMS)
against the OCPP spec. It plays the Charging Station and reads the answers of
the CSMS on the wire. Some stories need an operator step first, such as
provisioning an id token or asking the CSMS to send a command.

A control adapter does that step. It is a small HTTP server between Octane and
the public API of one CSMS. Octane sends every adapter the same requests, the
[control contract](https://github.com/evcorehq/octane/blob/main/docs/adr/0021-control-contract.md).
So Octane needs no code for any CSMS, and no CSMS carries test-only code. The
contract is an
[OpenAPI file](https://evcorehq.github.io/octane/control-contract/v1/openapi.yaml),
the same for every adapter.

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
| [citrineos/](citrineos/doc.go) | The CitrineOS v2.1.0 target, through the public REST and GraphQL APIs of CitrineOS |
| [cmd/citrineos-adapter/](cmd/citrineos-adapter/main.go) | The control adapter program for CitrineOS |
| [chargerocpp/](chargerocpp/doc.go) | The Charger-OCPP target, through the API of its web pages |
| [cmd/chargerocpp-adapter/](cmd/chargerocpp-adapter/main.go) | The control adapter program for Charger-OCPP |
| [codetics/](codetics/doc.go) | The Codetics OCPP 1.0.0 target, through its public HTTP API |
| [cmd/codetics-adapter/](cmd/codetics-adapter/main.go) | The control adapter program for Codetics OCPP |
| [dallmann/](dallmann/doc.go) | The OCPP.Core 1.10.0 target, through its server API and its management pages |
| [cmd/dallmann-adapter/](cmd/dallmann-adapter/main.go) | The control adapter program for OCPP.Core |
| [eveys/](eveys/doc.go) | The Eveys target, through the REST API of its gateway, and as the backend of the gateway |
| [cmd/eveys-adapter/](cmd/eveys-adapter/main.go) | The control adapter program for Eveys |
| [evserverlite/](evserverlite/doc.go) | The EV Supervision Lite target, through its REST API |
| [cmd/evserverlite-adapter/](cmd/evserverlite-adapter/main.go) | The control adapter program for EV Supervision Lite |
| [evtivity/](evtivity/doc.go) | The EVtivity CSMS 0.1.56 target, through its public REST API |
| [cmd/evtivity-adapter/](cmd/evtivity-adapter/main.go) | The control adapter program for EVtivity |
| [homeassistant/](homeassistant/doc.go) | The Home Assistant target, for its OCPP integration, through its REST API |
| [cmd/homeassistant-adapter/](cmd/homeassistant-adapter/main.go) | The control adapter program for Home Assistant |
| [iobroker/](iobroker/doc.go) | The ioBroker.ocpp target, through the states of ioBroker |
| [cmd/iobroker-adapter/](cmd/iobroker-adapter/main.go) | The control adapter program for ioBroker.ocpp |
| [nanocsms/](nanocsms/doc.go) | The nano-csms target, through the API of its web page |
| [cmd/nanocsms-adapter/](cmd/nanocsms-adapter/main.go) | The control adapter program for nano-csms |
| [ocppcs/](ocppcs/doc.go) | The OCPP CS target, through its REST API |
| [cmd/ocppcs-adapter/](cmd/ocppcs-adapter/main.go) | The control adapter program for OCPP CS |
| [ocppmanager/](ocppmanager/doc.go) | The OCPP Manager target, through its REST API |
| [cmd/ocppmanager-adapter/](cmd/ocppmanager-adapter/main.go) | The control adapter program for OCPP Manager |
| [opencpo/](opencpo/doc.go) | The OpenCPO Core target, through its REST API |
| [cmd/opencpo-adapter/](cmd/opencpo-adapter/main.go) | The control adapter program for OpenCPO Core |
| [savekar/](savekar/doc.go) | The Savekar EV target, through its REST API |
| [cmd/savekar-adapter/](cmd/savekar-adapter/main.go) | The control adapter program for Savekar EV |
| [steve/](steve/doc.go) | The SteVe 3.15.0 target, through its REST API and its web pages |
| [cmd/steve-adapter/](cmd/steve-adapter/main.go) | The control adapter program for SteVe |
| [lab/](lab/doc.go), [cmd/lab/](cmd/lab/main.go) | The lab: a contract certificate provider, its OCSP responder, and a log server, for the stories that need them |
| [template/](template/doc.go), [cmd/template-adapter/](cmd/template-adapter/main.go) | The start of a new adapter, to copy |
| [docs/write-an-adapter.md](docs/write-an-adapter.md) | The guide to write an adapter |
| [rig/](rig/run.sh) | A compose file for each CSMS, and the script that runs Octane stories against it |
| [Dockerfile](Dockerfile) | The image of one adapter program, chosen with the build argument `ADAPTER` |

## Requirements

- Go 1.26 or later.

## Install

```sh
go get github.com/evcorehq/octaneadapters
```

## Usage

Run the adapter for CitrineOS, and give its address to Octane:

```sh
CONTROL_LISTEN_ADDRESS=127.0.0.1:8100 \
CITRINEOS_API_URL=http://localhost:8080 \
CITRINEOS_GRAPHQL_URL=http://localhost:8090/v1/graphql \
  go run github.com/evcorehq/octaneadapters/cmd/citrineos-adapter@main

octane run --control-endpoint http://127.0.0.1:8100 ...
```

Each release also has an image for each program, for linux/amd64 and
linux/arm64:

```sh
docker run --publish 127.0.0.1:8100:8100 \
  --env STEVE_URL=http://steve.example.com:8180/steve \
  --env STEVE_PASSWORD --env STEVE_API_PASSWORD \
  ghcr.io/evcorehq/octane-adapters/steve-adapter:latest
```

The images are `citrineos-adapter`, `evtivity-adapter` and `steve-adapter`,
`codetics-adapter` from v0.2.0 on, and `lab` from v0.3.0 on. The next release
adds `chargerocpp-adapter`, `dallmann-adapter`, `eveys-adapter`,
`evserverlite-adapter`, `homeassistant-adapter`, `iobroker-adapter`,
`nanocsms-adapter`, `ocppcs-adapter`, `ocppmanager-adapter`, `opencpo-adapter`
and `savekar-adapter`.

Each program lists its settings, such as
[citrineos-adapter](cmd/citrineos-adapter/main.go). When you
set `CONTROL_TOKEN`, give Octane the same value in `OCTANE_CONTROL_TOKEN`.

Some stories of OCPP 2.0.1 and 2.1 need more than a CSMS: a provider of contract
certificates, its OCSP responder, or a server that takes a log. The program
`lab` plays these parties for any CSMS, and gives Octane their values. See
[docs/lab.md](docs/lab.md).

To run stories against a CSMS in Docker, with its adapter, use `rig/run.sh`. It
needs Docker, Git, OpenSSL and Go:

```sh
rig/run.sh evtivity
RIG_STORIES=scenarios/v16/authorize_idtag_blocked.story rig/run.sh evtivity
```

To write an adapter in Go, embed
[`control.Unsupported`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Unsupported)
in your own type and write the methods that your CSMS has an API for. Then
pass it to
[`control.Run`](https://pkg.go.dev/github.com/evcorehq/octaneadapters/control#Run).
The package checks every request against the OCPP rules, and writes every
answer of the contract.

[Write a control adapter](docs/write-an-adapter.md) is the guide, step by step.
It starts from a copy of [template/](template/doc.go). Its section
[Agentic](docs/write-an-adapter.md#agentic) has the prompt and the steps for a
coding agent, which writes the base from the source code or the OpenAPI file of
your CSMS.

## Adapters

| CSMS | Version | OCPP | Where | Maintainer |
| --- | --- | --- | --- | --- |
| [Charger-OCPP](https://github.com/Cyb0rg42/Charger-OCPP) | commit 97049cf | 1.6 | [chargerocpp/](chargerocpp/doc.go) | Alexis Sánchez |
| [CitrineOS](https://github.com/citrineos) | v2.1.0 | 1.6, 2.0.1, 2.1 | [citrineos/](citrineos/doc.go) | Alexis Sánchez |
| [Codetics OCPP](https://github.com/codetics-software/codetics-ocpp-rust) | 1.0.0 | 1.6, 2.0.1, 2.1 | [codetics/](codetics/doc.go) | Alexis Sánchez |
| [Eveys](https://github.com/eveys-mobility/OCPP) | commit c90d836 | 1.6 | [eveys/](eveys/doc.go) | Alexis Sánchez |
| [EV Supervision Lite](https://github.com/codetics-software/ev-server-lite) | commit 5f34f4c | 1.6, 2.0.1 | [evserverlite/](evserverlite/doc.go) | Alexis Sánchez |
| [EVtivity](https://github.com/EVtivity/evtivity-csms) | 0.1.56 | 1.6, 2.0.1, 2.1 | [evtivity/](evtivity/doc.go) | Alexis Sánchez |
| [Home Assistant OCPP](https://github.com/lbbrhzn/ocpp) | 0.15.1 | 1.6, 2.0.1, 2.1 | [homeassistant/](homeassistant/doc.go) | Alexis Sánchez |
| [ioBroker.ocpp](https://github.com/iobroker-community-adapters/ioBroker.ocpp) | 1.1.0 | 1.6 | [iobroker/](iobroker/doc.go) | Alexis Sánchez |
| [nano-csms](https://github.com/starepravo/nano-csms) | 0.3.1, commit cc53023 | 1.6 | [nanocsms/](nanocsms/doc.go) | Alexis Sánchez |
| [OCPP CS](https://github.com/apostoldevel/ocpp-cs) | image of 2026-03-15 | 1.6, 2.0.1 | [ocppcs/](ocppcs/doc.go) | Alexis Sánchez |
| [OCPP Manager](https://github.com/davbauer/ocpp-manager) | 8a9023e | 1.6 | [ocppmanager/](ocppmanager/doc.go) | Alexis Sánchez |
| [OCPP.Core](https://github.com/dallmann-consulting/OCPP.Core) | 1.10.0 | 1.6, 2.0.1, 2.1 | [dallmann/](dallmann/doc.go) | Alexis Sánchez |
| [OpenCPO Core](https://github.com/opencpo/opencpo-core) | commit b2d5ee8 | 1.6 | [opencpo/](opencpo/doc.go) | Alexis Sánchez |
| [Savekar EV](https://github.com/savekar-ev/OCPP-1.6-Charging-Point-Management-System) | commit e10d6eb | 1.6 | [savekar/](savekar/doc.go) | Alexis Sánchez |
| [SteVe](https://github.com/steve-community/steve) | 3.15.0 | 1.6 | [steve/](steve/doc.go) | Alexis Sánchez |

An adapter can also stay in the repository of its author. Open a pull request
that adds a line for it here.

## Dependencies

The standard library comes first. This module uses only these outside
modules:

| Module | Why |
| --- | --- |
| [github.com/evcorehq/ocpp16types](https://pkg.go.dev/github.com/evcorehq/ocpp16types) | The OCPP 1.6 types: the SDK checks every value against the spec with them |
| [github.com/evcorehq/ocpp21types](https://pkg.go.dev/github.com/evcorehq/ocpp21types) | The OCPP 2.1 types: the same check for an id token of OCPP 2.x |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto/ocsp) | The OCSP responder of the lab: the standard library has none |

## Documentation

- [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/octaneadapters): the API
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
