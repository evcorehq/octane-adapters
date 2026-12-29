# Reproduce a score

The Octane Score of each CSMS here comes from one command. You need Docker,
with 12 GB of memory for the largest setups, and no account anywhere:

```sh
git clone https://github.com/evcorehq/octaneadapters.git
cd octaneadapters
rig/run.sh steve score
```

It does this:

1. It builds one image with our side: Octane at the commit in
   [rig/octane.commit](../rig/octane.commit), every adapter, and the lab
   ([rig/Dockerfile](../rig/Dockerfile)).
2. It starts the CSMS of `rig/steve/compose.yaml`, with every version pinned. A
   CSMS without an image is built from its unchanged source at a pinned commit.
3. It runs every story of each OCPP version that the CSMS speaks.
4. It does step 2 and 3 three times. Each run of a version has a new server
   with an empty database. Octane keeps no result of an earlier run.
5. It prints the Octane Score, and writes it to
   `results/steve/score/score.txt`. Each run has its reports next to it, as
   JSON and as HTML, with the log of the CSMS in `compose.log`.

A run takes about 15 minutes for OCPP 1.6, and up to an hour for OCPP 2.0.1 or
2.1. `RIG_PARALLEL=1` does the three runs at the same time, on three servers.
It needs three times the memory.

Look at one story, and leave the CSMS running afterwards:

```sh
RIG_KEEP=1 rig/run.sh steve 1.6 boot_sequence_accepted
```

## The rule for the score

The score adds up 47 areas: 10 of OCPP 1.6, 17 of OCPP 2.0.1 and 20 of OCPP
2.1. An area gives the share of its stories that passed in all three runs. The
score is 1000 times the sum, divided by 47. A story that failed, was skipped,
or belongs to a version that the CSMS does not speak, gives nothing. So a CSMS
with OCPP 1.6 only gets 212 points at most. The rule is ADR 0045 of
[Octane](https://github.com/evcorehq/octane/tree/main/docs/adr).

## The rule for the setup

The setup must not cost a CSMS points. So, for each story that failed or was
skipped, we read the source of the CSMS and its log. When the reason was on our
side, we changed the setup, the adapter or the story. What is left is listed
under [Results](#results).

We never change the code of a CSMS. A setting is allowed when an operator can
set it too. These are the same for each CSMS:

- **TLS.** Each run makes its own certificates with
  [make-certificates.sh](../rig/make-certificates.sh): a root, a server
  certificate with an RSA key and one with an ECDSA key, and the client
  certificates of the station. OCPP 1.6 requires cipher suites for both kinds
  of key.
- **A TLS proxy** stands in front of a CSMS that has no TLS or lacks some of
  the required cipher suites, when its documentation says to use one. It is
  nginx with [tls-proxy.conf.template](../rig/tls-proxy.conf.template), and
  gives the client certificate to the CSMS in a header. A CSMS without
  passwords for stations gets none: security profile 2 needs a password, so TLS
  alone passes no story.
- **Stations of their own.** With `octane run --own-stations`, each story has a
  new station, so that a story does not see what an earlier one left behind.
- **The lab** ([lab.md](lab.md)) is the OCSP responder, the provider of
  contract certificates, the log server and the VAT service.
- **Test credentials** are in the compose files. They protect nothing.

## The setup of each CSMS

| CSMS | Version | OCPP | Security profiles | TLS |
| --- | --- | --- | --- | --- |
| [Codetics OCPP](../rig/codetics/compose.yaml) | 1.0.0, commit 6de8f71 | 1.6, 2.0.1, 2.1 | 0 to 3 | its own, both certificates on one port |
| [EVtivity](../rig/evtivity/compose.yaml) | 0.1.56 | 1.6, 2.0.1, 2.1 | 0 to 3 | its own, one server for each certificate |
| [CitrineOS](../rig/citrineos/compose.yaml) | 2.1.0, commit 4fd7599 | 1.6, 2.0.1, 2.1 | 0 to 3 | its own, one port for each certificate |
| [EV Supervision Lite](../rig/evserverlite/compose.yaml) | commit 5f34f4c | 1.6, 2.0.1 | 0 to 3 | proxy |
| [Eveys](../rig/eveys/compose.yaml) | commit c90d836 | 1.6 | 0 to 2 | proxy |
| [SteVe](../rig/steve/compose.yaml) | 3.15.0 | 1.6 | 0 to 3 | proxy |
| [OpenCPO Core](../rig/opencpo/compose.yaml) | commit b2d5ee8 | 1.6, 2.0.1 | 0 | none |
| [nano-csms](../rig/nanocsms/compose.yaml) | commit cc53023 | 1.6 | 0 | none |
| [OCPP CS](../rig/ocppcs/compose.yaml) | image of 2026-03-15 | 1.6, 2.0.1 | 0 | none |

The compose file of each CSMS says why each setting is there. These are the
ones that change a result:

- **Codetics OCPP**: the CSMS signs the certificates of stations with the CA of
  the rig, gets contract certificates from the lab, and allows bidirectional
  charging.
- **EVtivity**: two OCPP servers share a database, because one server takes one
  certificate. The adapter is the operator who signs certificate requests. The
  lab is the provider of contract certificates: EVtivity can issue them itself,
  but then it checks the signature of the EV, and the stories send none.
  EVtivity takes a client certificate only when it issued it, so the station
  asks for its first one before the stories
  ([setup.sh](../rig/evtivity/setup.sh)).
- **CitrineOS**: two more WebSocket servers have the ECDSA certificate. The lab
  is the provider of contract certificates in place of Hubject, which needs an
  account. For a station with a security profile, the adapter adds the EVSE and
  the connector, because CitrineOS adds none for a station that it knows. It
  stores a new password after the station has accepted it. CitrineOS asks VIES
  of the European Commission about VAT numbers, and the lab has that host name
  in the network of the rig.
- **EV Supervision Lite**: stations without a password are allowed, for
  security profile 0. The server makes the password of a station itself, and
  the adapter gives it to Octane (ADR 0047 of Octane).
- **Eveys**: the adapter is the backend that the gateway asks about stations
  and id tokens. All stories share one station, because the gateway stores a
  password only for a station that has booted before. The limit of connections
  per minute is higher, because all stations have one address.
- **SteVe**: the setting `octt-quirks-enabled` is on. Without it, SteVe refuses
  security profile 3 until the station has connected with another profile.
- **OpenCPO Core**: the limit of API requests per minute is higher.

## Results

The table of all scores comes with the last run.
