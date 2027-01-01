# Changelog

All notable changes to this project are listed in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
with the section names of Conventional Changelog. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Features

- The server certificates of the rig also have the name `host.docker.internal`, so
  a station in a container of its own can connect with TLS.

### Bug Fixes

- `make test-fuzz` opens no network connections. Before, some fuzz targets opened
  thousands in a second. On macOS no free port was left, and `make test-fuzz` failed
  with "can't assign requested address".
- `make test-fuzz` tries 20,000 inputs for each target, not as many as fit in 5
  seconds. With a time, Go sometimes fails with "context deadline exceeded" although
  no input failed.

### Documentation

- `CONTRIBUTING.md` says when the module path needs the major version, such as
  `/v2`.
- The testing guide names PostgreSQL 16, the oldest version that EVCore supports,
  in place of 19.

### Build System

- CI keeps the Go modules and the compiled code between runs, and skips its jobs
  on `main` when a pull request passed with the same files.
- `govulncheck` runs in the Test job of a pull request. The Security workflow
  runs every Sunday only.
- `scripts/release.sh` does not fuzz again: Full tests did it for the same files.
- `scripts/release.sh` also stops for an untracked file, and removes the local
  tag when a hook or a rule declines it at every push address of origin, so the
  release can run again.
- `make api-diff`, the check for a breaking change in CI and the annotations of
  CI handle a base without a `go.mod`, a long list of commits and a file name
  with a comma.
- CI shows the last diagnostic of a tool also when its output has no line break
  at the end.

## [v0.6.0] - 2026-12-30

Use this version with Octane v0.6.0 or later. The adapters refuse the id tokens and
commands of an older Octane. An adapter of v0.5.0 refuses the id tokens of Octane
v0.6.0.

### Features

- **Breaking:** an id token names its OCPP version, and the control contract checks
  it by the rules of that version (Octane ADR 0049). The body of
  `PUT /v1/id-tokens/{idTag}` has the required member `ocppVersion`, and
  `control.IDToken` the field `OCPPVersion`. Before, a token of OCPP 2.0.1 was
  checked by the rules of OCPP 2.1. So `control` accepted a token of 255
  characters or of type `VIN`, which OCPP 2.0.1 does not allow. It needs an
  Octane that sends the version.
- **Breaking:** a command names its OCPP version in the query parameter
  `ocppVersion`, and `control` refuses an action that a CSMS does not send in that
  version. Before, it accepted `ChangeConfiguration` for a station of OCPP 2.0.1.
- **Breaking:** the group of an id token of OCPP 2.x has a type, which the spec
  requires. The member `groupIdToken`, an object with `idToken` and `type`,
  replaces `groupId`, and `control.IDToken` has the field `GroupType`. CitrineOS
  stores the type. Codetics OCPP and ev-server-lite send each group with the type
  Central, so their adapters answer `not_supported` for another one.
- `control` checks `basicAuthPassword` by the rules of the version of the station:
  16 to 20 bytes in hexadecimal digits for OCPP 1.6, and a passwordString of 16 to
  64 characters for OCPP 2.0.1 and 2.1.
- The rig uses an Octane whose stations report the charging profiles that they
  accepted. CitrineOS now passes `chargingprofile_resume_powerfailure`, and its
  Octane Score is 794.
- In that Octane, the story `transaction_remotestop_rejected` asks only for what
  OCPP 1.6 requires. SteVe now passes it: 77 of 79 stories, and still 211 points.
- The setting `RIG_STORIES` of a `rig.env` is now `RIG_SMOKE_STORIES`: the few
  stories that CI runs. A score always runs every story.

### Bug Fixes

- The ev-server-lite adapter returns the password of a station of OCPP 1.6 as
  the server makes it: 20 bytes in hexadecimal digits, the value of
  AuthorizationKey. Before, it converted these digits once more. The station
  then sent 40 bytes, and OCPP 1.6 allows at most 20 (Security Whitepaper,
  A00.FR.205). That hid a fault of the server, which compares the digits and not
  the bytes. Two more stories now fail: `station_basicauth_accepted` and
  `station_tls_accepted`, and its Octane Score is 536.
- The control contract refuses more requests that are not valid, with HTTP 400: a
  body with text after its JSON value, a member that is `null`, an id token with
  an empty `type`, and a payment without an `evseId`. It also refuses
  `GetCertificateChainStatus` as a command, because the station sends that
  message (OCPP 2.1, use case M07).
- An adapter answers `not_supported` for more fields that its CSMS has no place
  for. Before, it left them out:
  - SteVe: unknown fields of SendLocalList, SetChargingProfile,
    RemoteStartTransaction and DeleteCertificate, a `transactionId` in the profile
    of a RemoteStartTransaction, and an `idTagInfo` that is not what SteVe stores.
  - EVtivity: unknown fields of a payment, and another attribute or instance of
    the password variable.
  - CitrineOS: unknown fields of a payment.
  - The template: the serial number and the organization of a station.
- The CitrineOS adapter handles one registration of a station at a time, so that
  its commands use the OCPP version that CitrineOS has.
- The Codetics adapter sends a ClearChargingProfile as it is when the API for
  profiles can't say the same. It does not send a charging profile a second time
  after an answer 401 or 5xx.
- The Codetics and CitrineOS adapters count a QR code as refused only when the
  CSMS refused the code. A server error or a wrong API token is now an error.
- The Codetics and EVtivity adapters escape the station in the address of a QR
  code.
- The EVtivity and CitrineOS adapters refuse a limit without an amount, and the
  EVtivity adapter one that is too large. Before, they sent a wrong amount.
- `evtivity-adapter` stops when only one of `EVTIVITY_CA_CERT_FILE` and
  `EVTIVITY_CA_KEY_FILE` is set.
- The CitrineOS adapter sets the OCPP version of a known station after a restart
  of the adapter. An answer without any confirmation is now `csms_refused`.
- The Eveys adapter also stores a new password when the station answers
  `RebootRequired`.
- `codetics.New`, `evtivity.New` and `template.New` refuse a configuration without
  `HTTPClient` or `CommandDone`, as the other adapters do.
- The lab answers an OCSP request with the hash algorithm of the request, so a
  CSMS that asks with SHA-1 finds its certificate. It keeps the whole subject of
  a certificate signing request, such as its domainComponent.
- A score keeps the log of the CSMS for each OCPP version, as `compose-1.6.log`.
  Before, the last version replaced the logs of the others.
- `rig/run.sh <csms> score` prints its score with the Bash 3.2 of macOS. Before,
  it stopped after the last story, unless `RIG_PARALLEL=1` was set.

### Code Refactoring

- The adapters share the code for an HTTP exchange, for the account of a driver
  and for the log of late commands in `internal/csms`. Their programs share one
  test in `internal/testutil`.
- The rig makes no `server.pem` and no `proxy.pem` any more. Nothing used them.

### Documentation

- The guides of the EVtivity and EV Supervision Lite adapters say that the
  adapter ignores the interval of a BootNotification answer. The guides of SteVe
  and nano-csms name the right limits of id tokens.

### Build System

- `make format` runs the formatters of golangci-lint. It needs no gci, gofumpt,
  golines or ripgrep any more.
- CI runs the examples, `go mod verify` and the fuzz settings in one place each.
- `make test-fuzz` fails when a package does not compile. Before, it left out the
  fuzz targets of that package and passed.
- CI also shows the compile errors of `go vet` at their line in the pull request.
- `rig/octane.commit` and the docs name the new commit ids of Octane, whose
  history was rewritten. The Octane code is the same.

## [v0.5.0] - 2026-12-29

### Features

- An adapter for the gateway of [Eveys](https://github.com/eveys-mobility/OCPP),
  for OCPP 1.6: the package `eveys`, the program `cmd/eveys-adapter` and
  `rig/eveys`. It is the backend that the gateway asks about stations and id
  tokens too. It sets each BootNotification answer and id token status, and sends
  every command except DeleteCertificate.
- An adapter for
  [EV Supervision Lite](https://github.com/codetics-software/ev-server-lite), for
  OCPP 1.6 and 2.0.1: the package `evserverlite`, the program
  `cmd/evserverlite-adapter` and `rig/evserverlite`. It sets up stations and id
  tokens, and sends every command that the server has an API for.
- An adapter for [nano-csms](https://github.com/starepravo/nano-csms), for OCPP
  1.6: the package `nanocsms`, the program `cmd/nanocsms-adapter` and
  `rig/nanocsms`. It sends every command of OCPP 1.6, without the ones of the
  Security Whitepaper.
- An adapter for [OpenCPO Core](https://github.com/opencpo/opencpo-core), for
  OCPP 1.6: the package `opencpo`, the program `cmd/opencpo-adapter` and
  `rig/opencpo`. It sets up stations and id tokens, and sends each command.
- An adapter for [OCPP CS](https://github.com/apostoldevel/ocpp-cs), for OCPP 1.6
  and 2.0.1: the package `ocppcs`, the program `cmd/ocppcs-adapter` and
  `rig/ocppcs`. It sends each command that OCPP CS knows. OCPP CS accepts every
  station and every id token, so stories that need another answer are skipped.
- `rig/run.sh <csms> score` runs every story three times on new servers and
  prints the Octane Score. It needs Docker only: one image has Octane, the
  adapters and the lab. [Reproduce a score](docs/reproduce-a-score.md) has the
  setup of each CSMS and what each lost story is about.
- `rig/citrineos` starts CitrineOS 2.1.0 from its source, with an RSA and an
  ECDSA certificate.
- The rigs for SteVe, Eveys and EV Supervision Lite have TLS, through a proxy
  as their documentation says.
- A `control.Target` can implement `PasswordMaker`, for a CSMS that makes the
  password of a station itself. The adapter for EV Supervision Lite does, so it
  has security profiles 1 to 3. It also changes the password and the security
  profile of a station, and sends the certificate commands. `evserverlite.Config`
  needs `CommandDone` for that: `New` returns `ErrConfig` without it.
- The adapters for CitrineOS and EVtivity pay at a terminal, scan QR codes,
  limit a transaction and set the prepaid balance of a driver. The one for
  Codetics OCPP also sets a tariff.
- The adapter for SteVe has security profile 3, SetChargingProfile,
  RemoteStartTransaction with a charging profile, and DeleteCertificate.
- The adapter for EVtivity signs the certificate requests of stations, with the
  CA in `EVTIVITY_CA_CERT_FILE` and `EVTIVITY_CA_KEY_FILE`.
- The lab answers as a contract certificate pool at `/pool`, for Codetics OCPP
  and EV Supervision Lite. It is the contract certificate provider of EVtivity
  too.
- The lab checks VAT numbers like VIES of the European Commission, for
  CitrineOS.

### Bug Fixes

- The adapter for Codetics OCPP sets, clears and updates charging profiles with
  the API for profiles. Codetics OCPP kept no profile that the adapter sent as a
  raw command, so a station could not ask for it again.
- When a CSMS refuses a request for its own settings with the status 502 or 504,
  the adapter for Codetics OCPP reports it. Only for a command does it mean that
  the station did not accept it.
- The adapter for Eveys stores a new password when the station has accepted it.
- The adapter for SteVe asks for an empty local list when the list of the request
  has no entries.
- The adapter for CitrineOS does the same in OCPP 1.6, and adds the connector of
  a station with a security profile.
- An accepted id token can have several transactions at the same time, so that
  one that a story left open does not block the next story.
- The adapter for EVtivity waits until EVtivity notices that a station
  disconnected, before it gives the station a lower security profile. EVtivity
  refused that step sometimes, and all later stories of the run failed.

### Documentation

- The README and the guide link the OpenAPI file of the control contract at its
  fixed address, and the page of Octane that makes an adapter from it.

### Build System

- `scripts/release.sh` stops when the Full tests workflow did not pass for the
  files that it releases.
- CI and the Weekly workflow run the tests on the latest stable Go only. The
  other CI jobs still compile the module with the minimum version in `go.mod`.
- CI runs the short checks in one job. The Weekly workflow runs on Sundays and on
  `release/` branches, not on each merge to `main`. The Dependency Review
  workflow is removed; `govulncheck` still checks each pull request.
- The workflow Weekly is now Full tests, and Weekly Security is now Security.

## [v0.4.0] - 2026-12-28

### ⚠ BREAKING CHANGES

- The repository `octane-adapters` is now `octaneadapters`. The module path is
  `github.com/evcorehq/octaneadapters`. The package names do not change.
  The versions up to v0.3.0 keep the old path. The container images keep their
  names.

### Documentation

- Each package has a README with its overview, its examples if it has any, and an
  index. `make readmes` writes them from the Go doc comments, and CI checks
  them.
- New examples for every adapter, the template and the log server of `lab`. The
  module page lists the packages.

### Build System

- Dependabot looks for new versions on the first day of every other month, at
  00:00 UTC, and no longer every Monday.

## [v0.3.0] - 2026-12-28

### Features

- Package `lab` and the program `cmd/lab`: an OCSP responder with two contract
  certificates, and a log server, for the Octane stories that need them. It
  works next to any CSMS and has an image, `lab`. It was the program `peers` of
  `ocpp-conformance` (ADR 0001).
- The lab has a contract certificate provider with the HTTP API of the Hubject
  Plug&Charge ecosystem: a CSMS gets V2G certificates for stations and the
  responses for an EV (OCPP 2.x, use cases A02, M01 and M02).
- `GET /ocsp/requests` of the lab lists the certificates that a CSMS asked the
  OCSP responder about. The value `ocsp-requests-location` names it.

### Bug Fixes

- The CitrineOS adapter accepts an id token with a group that no operator step
  provisioned, as in the parentIdTag of OCPP 1.6. It adds the group with the
  status `Invalid`. It answered `csms_refused` before, so Octane blamed the CSMS.

### Documentation

- The guide says that `ErrCSMSRefused` counts as a fault of the CSMS, not of the
  test setup (Octane ADR 0034), and links the guide of the Octane website.
- The release steps include the README and the Octane website.
- The guide of the lab says that Octane needs it for OCPP 2.0.1 too: its ISO 15118
  stories test both versions.

## [v0.2.0] - 2026-12-26

### Features

- Package `codetics` and the program `cmd/codetics-adapter`: the control adapter
  for Codetics OCPP 1.0.0, for stations of OCPP 1.6, 2.0.1 and 2.1.
  `rig/codetics/` builds the CSMS from its source and starts it.

### Build System

- The Release workflow accepts only a signed tag again. The tag v0.1.0 has no
  signature and stays as it is.
- The rigs use an Octane that answers the commands no story waits for, so the rig
  for SteVe runs without its setting for the OCA test tool.
- The rigs use the Octane whose stations report the transaction limits that they
  support (OCPP 2.1, E16.FR.12), and whose story sends `EnterService` as a
  default control (R04.FR.14).
- `scripts/annotate-go-diagnostics.sh` also works with bash 3.2, the version of
  macOS.

## [v0.1.0] - 2026-12-26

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
  rules for an adapter in this repository are in `CONTRIBUTING.md`. Its section
  "Agentic" has a prompt and the steps for a coding agent, which writes the base
  of an adapter from the source code or the OpenAPI file of a CSMS.
- Package `evtivity` and the program `cmd/evtivity-adapter`: the control adapter
  for EVtivity CSMS 0.1.56, for stations of OCPP 1.6, 2.0.1 and 2.1.
- Package `steve` and the program `cmd/steve-adapter`: the control adapter for
  SteVe 3.15.0, for stations of OCPP 1.6. It uses the REST API, and the web
  pages for what the API lacks.
- `rig/run.sh`: starts a CSMS and its adapter in Docker and runs Octane stories
  against it. `rig/evtivity/` and `rig/steve/` start the CSMSs. Before the
  stories it runs `octane adapter check` against the adapter.
- Package `citrineos` and the program `cmd/citrineos-adapter`: the control
  adapter for CitrineOS v2.1.0, with its `Dockerfile`. They come from
  `evcorehq/ocpp-conformance`.

### Bug Fixes

- Package `citrineos` stores the OrganizationName of a station of OCPP 2.0.1 or
  2.1. CitrineOS signs a certificate of the station only with it.
- Package `control`: the registration of a station without an `ocppVersion` gets
  `400 invalid_request`, as the OpenAPI file of the contract says, and no longer
  `501`.

### Build System

- Each release publishes one image for each adapter, for linux/amd64 and
  linux/arm64: `ghcr.io/evcorehq/octane-adapters/<adapter>`.
- The Release workflow accepts an annotated tag without a signature. It refuses a
  tag with a signature that is not valid.
- The workflow "Rig" checks the adapters for EVtivity and SteVe with
  `octane adapter check`, and runs the boot and connection stories of Octane
  against both CSMSs, for each OCPP version that they have.
- Add the shared tooling of the evcore Go repositories: CI (lint, tests with
  the race detector, API diff), Makefile, release script, docs layout,
  AGENTS.md and the license files.
