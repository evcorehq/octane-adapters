# Write a control adapter

This guide shows how to write a control adapter for your CSMS, so that Octane
can test it without a person at the operator screen. It uses Go. For another
language, read [In another language](#in-another-language) first.

## What an adapter does

Octane plays the Charging Station and judges the CSMS only from the OCPP
messages on the wire. Some stories need an operator step: "the CSMS knows this
id token as Blocked", or "the CSMS sends a Reset now". Octane asks the adapter
for that step over HTTP, and the adapter asks your CSMS through its own API.

```text
Octane ── control contract (HTTP) ──> adapter ── your API ──> CSMS
Octane <──────────────── OCPP over WebSocket ───────────────> CSMS
```

An adapter never says whether a test passes. It has two duties: do the whole
step, or say why it cannot.

## Before you start

You need:

- Go 1.26 or later, and a CSMS that you can start and may test.
- The address where stations connect to it with OCPP-J.
- An API that can do at least one of the steps in the next table. Commands are
  the most useful one.

| Step | Method of `control.Target` | What your API must be able to do |
| --- | --- | --- |
| Register a station | `RegisterStation` | Make a station id known, with its password when it has one |
| Set the boot answer | `SetBootNotification` | Choose Accepted, Pending or Rejected for a station |
| Provision an id token | `ProvisionIDToken` | Store a token with a status, an expiry date and a group |
| Send a command | `SendCommand` | Send any OCPP request with the given payload to a station |
| Limit a transaction (2.1) | `LimitTransaction` | Set a maximum cost, energy, time or state of charge |
| Charging profiles on or off (2.1) | `ProvideChargingProfiles` | Choose whether an EV gets a charging profile |
| Pay at a terminal (2.1) | `Pay` | Start a payment as a payment terminal does |
| Scan a QR code (2.1) | `ScanQRCode` | Pay on the web page behind the code of an EVSE |

You do not need all of them. Octane skips a story when its step is not
supported.

## 1. Copy the template

In this repository, copy two folders and put the name of your CSMS in place of
`template`:

```sh
cp -r template mycsms
cp -r cmd/template-adapter cmd/mycsms-adapter
grep -rl template mycsms cmd/mycsms-adapter | xargs sed -i 's/template/mycsms/g'
go test ./mycsms ./cmd/mycsms-adapter
```

In your own repository, copy the same two folders, change the import path of the
package to yours, and run
`go get github.com/evcorehq/octane-adapters@main`. Keep the import of `control`.

The template already works, against a CSMS that does not exist. Each comment that
starts with "Adapt" marks a place to change.

## 2. Connect to your API

Change `Config` to what your API needs, such as its address, a key or a user name.
Read the values from the environment in `main.go`. Never write a secret into the
code.

Then change `send` and `statusError`. They turn each failure into one of the
errors of package `control`:

| Error | Use it when | Octane then |
| --- | --- | --- |
| `ErrNotSupported` | the CSMS has no API for the step, or for one field of it | skips the story |
| `ErrUnknownStation` | the CSMS does not know the station | fails the story as a setup error |
| `ErrCSMSRefused` | the CSMS refuses the request | fails the story as a setup error |
| `ErrCSMSUnavailable` | the adapter gets no answer from the CSMS | fails the story as a setup error |

Wrap the error with `%w` and add the text that the CSMS sent. That text is in
the log of the story, and it is often all that a person needs to find the cause.

## 3. Write the steps

Write one method at a time. Remove a method that your CSMS has no API for:
`control.Unsupported` then answers for it.

Package `control` has checked the request before it calls your method. A status
is one of the spec, an action is one that a CSMS sends, and a payload is a JSON
object.

Four rules hold for each method:

1. **Never ignore a field.** When your CSMS cannot store the group of a token,
   return `ErrNotSupported`. Without that error, the story tests something else
   than it says, and its result is wrong.
2. **Make a step repeatable.** `RegisterStation`, `SetBootNotification` and
   `ProvisionIDToken` run again in each story. The second call with the same
   values must work, and a call with other values must replace the old ones.
3. **Answer within 10 seconds.** Octane ends the call after that time.
4. **Do only the step.** Do not add a command, a retry of a command or a fix
   for a wrong answer of the CSMS. The story would hide a fault of the CSMS.

### What a CSMS can do that surprises you

Look for each of these in your CSMS. They came up in the adapters of this
repository:

- **It locks an account after wrong passwords, or limits sign-ins.** Sign in
  once, keep the access token, and sign in again only when the CSMS refuses the
  token.
- **It has more than one switch for a station.** A station can exist and still
  wait for an approval, or stay blocked from an earlier story. Set all of them.
- **It stops a transaction of a token that belongs to nobody.** Give each
  accepted token a user or a driver.
- **It looks at a token of OCPP 1.6 in several places.** OCPP 1.6 has no type
  of a token, so a second token with the same text can win.
- **Its search finds parts of a text.** Compare the whole id in each row.
- **It keeps its settings in memory for some time.** Do not change a setting
  for one story. Set it before the CSMS starts.
- **It numbers some requests itself**, such as the `reservationId` or the
  `requestId`. That is right: a story reads the number on the wire. Say it in
  the documentation of the adapter.
- **It has no API for a step, only a web page.** An adapter can use the page: sign
  in, read the hidden token of the form, and send the form. Keep the session,
  and sign in again when the CSMS shows the page to sign in. Look for the message
  of an error in the answer, because its status is often 200.
- **It has its own names for the members of a command.** Return
  `ErrNotSupported` for a member that has no name there.
- **It sends its own configuration after each boot.** You cannot stop that in an
  adapter. Look for a setting of the CSMS, such as one for certification tools.
- **It keeps a command for a station that is not connected.** The command would
  reach a later story. Turn that off, and return `ErrCSMSRefused`.

### Commands

Find out when your API answers: when the command is sent, or when the station
has answered it. In the second case the adapter must not wait. In a story the
station answers only after the control call has ended.
`control.InBackground`, which the template uses, waits a short time for an early
refusal and then lets the request go on.

A station that answers with a CALLERROR, or not at all, is not an error of the
step. The CSMS did send the command.

### Passwords

In OCPP 1.6 `BasicAuthPassword` holds the bytes of the password in hexadecimal
digits. In OCPP 2.0.1 and 2.1 it is the text that the station sends.

## 4. Test it without the CSMS

The tests of the template run each method against a fake CSMS on `httptest`.
Change the requests in them to those of your API. Test that:

- each step sends the request that you expect;
- a field that the CSMS cannot store gives `ErrNotSupported`, and no request;
- an answer of each kind gives the right error.

## 5. Try it by hand

Start your CSMS and the adapter, then do a step:

```sh
CONTROL_LISTEN_ADDRESS=127.0.0.1:8100 CSMS_API_URL=http://localhost:8080 \
  go run ./cmd/mycsms-adapter

curl -i -X PUT http://127.0.0.1:8100/v1/id-tokens/BLOCKED01 \
  -H 'Content-Type: application/json' -d '{"status":"Blocked"}'
```

You get `204`, or a JSON body that says what failed. Check in your CSMS that the
token is there.

Then let [Octane](https://github.com/evcorehq/octane) send each operation, and
requests that the contract forbids:

```sh
octane adapter check http://127.0.0.1:8100 --csms-endpoint ws://localhost:9000
```

Each line says `works`, `not supported` or `breaks the contract`. The adapter is
ready for stories when no line says `breaks the contract`. With
`--csms-endpoint`, the last line shows that a command arrives at a station.

## 6. Run stories

Run one story for each step. Start with the boot, because each other story needs
it:

```sh
octane run scenarios/v16/boot_sequence_accepted.story \
  --csms-endpoint ws://localhost:9000 \
  --control-endpoint http://127.0.0.1:8100
```

To write the addresses only once, put them into a
[connection profile](https://github.com/evcorehq/octane/blob/master/website/docs/concepts/profiles.md)
and use `--connection`.

| Step | A story of OCPP 1.6 to try, in `scenarios/v16/` |
| --- | --- |
| Register a station | `boot_sequence_accepted.story` |
| Provision an id token | `authorize_idtag_blocked.story` |
| Send a command | `station_reset_soft_accepted.story` |

Some stories need parameters. Octane names the ones that are missing; give each
one with `--param name=value`.

When a story fails, read the messages on the wire in the report first. They show
which side is wrong:

- The step failed: the log of the story has the error of the adapter.
- The step worked, but the CSMS sent something else than the step asked for: the
  adapter sent a wrong request.
- The CSMS got the right request and broke the spec: you found a fault of the
  CSMS. Do not change the adapter for it.

## 7. Start it with one command

Add a folder `rig/mycsms/` with two files:

- `compose.yaml` starts your CSMS and the adapter, with images at a fixed version
  and test credentials only. Give each service a health check. A TLS server can
  read its files from `.cache/rig/tls`; `rig/make-certificates.sh` lists them.
- `rig.env` holds the addresses for stations and the stories to run.

[rig/evtivity/](../rig/evtivity/compose.yaml) uses the images of the CSMS, and
[rig/steve/](../rig/steve/compose.yaml) builds the CSMS from its source. Then one
command starts everything, runs the stories and stops it:

```sh
rig/run.sh mycsms
```

Add the name to the matrix in `.github/workflows/rig.yml`, so that CI runs it too.

## 8. Share it

Your adapter can join this repository or stay in yours. The rules are in
[CONTRIBUTING.md](../CONTRIBUTING.md#adapters).

## In another language

An adapter is an HTTP server with JSON bodies, so any language works. Octane
describes the contract in an
[OpenAPI file](https://github.com/evcorehq/octane/blob/master/docs/control-contract/openapi.yaml),
from which many tools make the server code. The reasons are in
[ADR 0021](https://github.com/evcorehq/octane/blob/master/docs/adr/0021-control-contract.md)
and
[ADR 0031](https://github.com/evcorehq/octane/blob/master/docs/adr/0031-operator-steps-of-ocpp-2-1.md).
Without package `control`, your program also has to:

- decode the ids in the path: an id token may hold `/`, `?` or `%`;
- check each request, and answer `400 invalid_request` for a value that the
  spec does not allow or a field that the contract does not have;
- answer each error with the body `{"error": "<code>", "message": "<text>"}`;
- check the bearer token, when you set one.

The steps 2 to 8 are the same.
