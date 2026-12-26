# 0001. The lab lives next to the adapters

- Status: Accepted
- Date: 2026-12-26

## Context

Some Octane stories need more than a station and a CSMS. A CSMS asks an OCSP
responder about a contract certificate (OCPP 2.1 Part 2, C07 and M06), and a
station uploads a log to a server (N01). Octane plays only the station.

A program for these parties exists in `ocpp-conformance`, the test rig of the
evcore engine. Nobody else can use it without that rig, although it knows
nothing about the engine.

## Decision

The program moves to this repository, as the package `lab` and the program
`cmd/lab`. Each release publishes its image, as for an adapter.

The lab knows no CSMS. It speaks the protocols of the parties that it plays, so
every CSMS gets the same answers. It gives Octane its values in the file that
`--values-file` takes, so Octane needs no code for it.

The OCSP responder uses `golang.org/x/crypto/ocsp`. The standard library has no
OCSP, and that module belongs to the Go project.

## Consequences

- Anybody can run the stories that need these parties, with one container.
- `ocpp-conformance` uses the program at the version in its `go.mod`.
- The module has one more dependency. A program that imports only `control` does
  not compile it.
- The lab judges nothing. Octane decides, from what it sees.
