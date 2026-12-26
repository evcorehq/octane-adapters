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

### Build System

- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
