# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Features

- Package `control`: the SDK for a control adapter in Go. It serves Octane's
  control contract, version 1 (Octane ADR 0021 and 0031), for any CSMS, given a
  `Target` for it. It comes from `evcorehq/ocpp-conformance`.
- `control.Unsupported`: a `Target` that supports nothing. An adapter embeds it
  and writes only the operations that its CSMS has an API for.
- `control.Run`: serves the contract until its context ends, with the listen
  address and the bearer token from the environment, one log line for each
  request and a clean stop.
- `control.InBackground`: sends a command to a CSMS that answers only after the
  station has answered, without a wait for the station.
- Package `template` and the program `cmd/template-adapter`: the start of a new
  adapter, to copy.
- `docs/write-an-adapter.md`: the guide to write an adapter, step by step. The
  rules for an adapter in this repository are in `CONTRIBUTING.md`.
- Package `evtivity` and the program `cmd/evtivity-adapter`: the control adapter
  for EVtivity CSMS 0.1.56, for stations of OCPP 1.6.
- `rig/run.sh`: starts a CSMS and its adapter in Docker and runs Octane stories
  against it. `rig/evtivity/` is the first one.
- Package `citrineos` and the program `cmd/citrineos-adapter`: the control
  adapter for CitrineOS v2.1.0, with its `Dockerfile`. They come from
  `evcorehq/ocpp-conformance`.

### Build System

- The workflow "Rig" runs the boot and connection stories of Octane against
  EVtivity.
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
