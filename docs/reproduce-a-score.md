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
   JSON and as HTML, with the log of the CSMS in `compose-1.6.log`, and so on
   for each version.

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

The number after each version is the stories that passed in all three runs, of
all stories that count. A CSMS that speaks only OCPP 1.6 reaches 212 at most.

| CSMS | Octane Score | OCPP 1.6 | OCPP 2.0.1 | OCPP 2.1 |
| --- | --- | --- | --- | --- |
| Codetics OCPP | 984 | 79/79 | 226/226 | 291/305 |
| EVtivity | 908 | 77/79 | 215/226 | 273/305 |
| CitrineOS | 794 | 58/79 | 222/226 | 244/305 |
| EV Supervision Lite | 542 | 77/79 | 215/226 | - |
| SteVe | 211 | 77/79 | - | - |
| Eveys | 188 | 71/79 | - | - |
| OCPP CS | 146 | 55/79 | 27/226 | - |
| OpenCPO Core | 139 | 64/79 | 0/226 | - |
| nano-csms | 123 | 60/79 | - | - |

Measured on 2026-12-29 with the setup above. Six things differ from a run of
`rig/run.sh` today:

- The machine could not build images, so these were put together from the same
  commits and versions by hand. The compose files build or pull them. CI does
  that for each CSMS and runs a few stories, which pass.
- Some versions of a CSMS ran again after a last fix of the setup, and the others
  did not.
- CitrineOS ran with Octane from the branch that became commit `826eb5f`. The
  other CSMSs ran with the older commit `cfe07eb`, whose stations do not report
  their charging profiles by themselves. Codetics OCPP, EVtivity, EV Supervision
  Lite, SteVe and Eveys ran once more with the new one, and lost no other story.
- The story `transaction_remotestop_rejected` changed after these runs, so only
  that story ran again, three times on each CSMS. They all pass it.
- The three runs of a CSMS ran at the same time (`RIG_PARALLEL=1`).
- The adapter of EV Supervision Lite converted the password of OCPP 1.6 once more,
  which hid a fault of the server. A new run loses two more stories,
  `station_basicauth_accepted` and `station_tls_accepted`: the server compares
  the hexadecimal digits of the password, not the bytes that they stand for.

The lists below say what each lost story is about. When nothing else is said, the
reason is in the CSMS.

### Codetics OCPP

- OCPP 2.1, 1 story (`evneeds_dynamiccontrol_noprofile`): it has no way to say
  that an EV gets no charging profile.
- OCPP 2.1, 6 stories: it does not know the id token of a payment at the
  terminal of the station, and answers `Unknown`. Its setting
  `AUTHORIZE_UNKNOWN_TOKENS` would accept every unknown id token.
- OCPP 2.1, 1 story (`payment_vatnumber_validated`): it checks no VAT number
  without a payment provider, which is code that an operator adds.
- OCPP 2.1, 4 stories: the answer to Authorize has no `allowedEnergyTransfer`.
- OCPP 2.1, 2 stories (`v2x_chargingonly_upgraded`, `v2x_needs_notallowed`): it
  has no list of the energy transfer modes of a driver.

### EVtivity

- OCPP 1.6, 1 story (`station_subprotocol_negotiated`): it refuses a connection
  that offers only an unknown subprotocol. The specification asks for a
  handshake without a subprotocol, after which the CSMS closes the connection.
- OCPP 1.6, 1 story (`transaction_reservation_parentidtag_accepted`): an id
  token has no group.
- OCPP 2.0.1, 1 story (`chargingstation_boot_messages_refused`): it closes the
  connection of a rejected station, in place of an answer `SecurityError`.
- OCPP 2.0.1, 1 story (`chargingstation_subprotocol_negotiated`): it refuses a
  connection that offers only an unknown subprotocol. The specification asks for
  a handshake without a subprotocol, after which the CSMS closes the connection.
- OCPP 2.0.1, 1 story (`evschedule_exceeding_renegotiated`): it accepts a
  schedule of the EV that is above the limit.
- OCPP 2.0.1, 6 stories: an id token has no group.
- OCPP 2.0.1, 1 story (`securityprofile_upgrade_accepted`): it still accepts a
  station with its old security profile after an upgrade.
- OCPP 2.0.1, 1 story (`variablemonitor_clear_split`): it does not split a
  ClearVariableMonitoring at the limit of the station.
- OCPP 2.1, 2 stories (`chargingprofile_dynamic_pulled`,
  `v2x_dynamicprofile_pulled`): the answer to PullDynamicScheduleUpdate has no
  `scheduleUpdate`.
- OCPP 2.1, 2 stories (`chargingprofile_resume_powerfailure`,
  `chargingstation_reset_resume_profile`): it sends the charging profile no
  second time after a restart of the station.
- OCPP 2.1, 1 story (`chargingstation_boot_messages_refused`): it closes the
  connection of a rejected station, in place of an answer `SecurityError`.
- OCPP 2.1, 1 story (`chargingstation_subprotocol_negotiated_ocpp21`): it
  refuses a connection that offers only an unknown subprotocol. The
  specification asks for a handshake without a subprotocol, after which the CSMS
  closes the connection.
- OCPP 2.1, 1 story (`evcertificate_install_multiple`): the answer for an EV
  with more than one contract has no `remainingContracts`.
- OCPP 2.1, 1 story (`evneeds_dynamiccontrol_noprofile`): it has no way to say
  that an EV gets no charging profile.
- OCPP 2.1, 1 story (`evschedule_exceeding_renegotiated`): it accepts a schedule
  of the EV that is above the limit.
- OCPP 2.1, 6 stories: an id token has no group.
- OCPP 2.1, 2 stories (`networkconfiguration_set_accepted`,
  `networkprofile_set_credentials`): its API sends no password of a station in
  SetNetworkProfile or in the variables of a network configuration.
- OCPP 2.1, 1 story (`payment_receipt_bycsms`): it gives no address of a
  receipt.
- OCPP 2.1, 1 story (`payment_vatnumber_validated`): the answer to
  VatNumberValidation has no `evseId`.
- OCPP 2.1, 1 story (`prepaid_balance_accepted`): it repeats the limit of a
  prepaid card in a later answer of the transaction.
- OCPP 2.1, 1 story (`securityprofile_upgrade_accepted`): it still accepts a
  station with its old security profile after an upgrade.
- OCPP 2.1, 1 story (`tariff_driver_received`): it gives the tariff of a driver
  an id of its own, not the one of the operator.
- OCPP 2.1, 3 stories (`transactionlimit_energy_both`,
  `transactionlimit_energy_csms`, `transactionlimit_time_csms`): the operator
  can limit only the cost of a transaction.
- OCPP 2.1, 4 stories: the answer to Authorize has no `allowedEnergyTransfer`.
- OCPP 2.1, 2 stories (`v2x_chargingonly_upgraded`, `v2x_needs_notallowed`): it
  has no list of the energy transfer modes of a driver.
- OCPP 2.1, 1 story (`variablemonitor_clear_split`): it does not split a
  ClearVariableMonitoring at the limit of the station.

### CitrineOS

- OCPP 1.6, 4 stories: its API cannot send InstallCertificate.
- OCPP 1.6, 2 stories (`certificate_renew_accepted`,
  `certificate_renew_rejected`): its API cannot send ExtendedTriggerMessage.
- OCPP 1.6, 10 stories: its API cannot send ReserveNow.
- OCPP 1.6, 1 story (`datatransfer_vendor_unknown`): the answer to a
  DataTransfer of an unknown vendor has another status than `UnknownVendorId`.
- OCPP 1.6, 2 stories (`firmware_signed_update_accepted`,
  `firmware_signed_update_signature_invalid`): its API answers
  SignedUpdateFirmware with HTTP 500.
- OCPP 1.6, 1 story (`log_security_upload_accepted`): its API cannot send
  GetLog.
- OCPP 1.6, 1 story (`station_securityprofile_upgrade_accepted`): it still
  accepts a station with its old security profile after an upgrade.
- OCPP 2.0.1, 1 story (`contract_hashdata_accepted`): it asks the OCSP responder
  with a wrong serial number when the first bit of the number is set.
- OCPP 2.0.1, 1 story (`evneeds_renegotiated_again`): it takes the limit of the
  running profile as the highest limit for a new one, and rejects the needs of
  the EV.
- OCPP 2.0.1, 1 story (`evschedule_exceeding_renegotiated`): it accepts a
  schedule of the EV that is above the limit.
- OCPP 2.0.1, 1 story (`securityprofile_upgrade_accepted`): it still accepts a
  station with its old security profile after an upgrade.
- OCPP 2.1, 16 stories: its API cannot send a message of the story, such as
  ClearTariffs or RequestBatterySwap.
- OCPP 2.1, 14 stories: its API refuses a value of OCPP 2.1 in the command, such
  as the reset type `ImmediateAndResume` or the profile kind `Dynamic`.
- OCPP 2.1, 1 story (`contract_hashdata_accepted`): it asks the OCSP responder
  with a wrong serial number when the first bit of the number is set.
- OCPP 2.1, 1 story (`deralarm_undervoltage_reported`): it refuses a valid
  message of the station with FormatViolation.
- OCPP 2.1, 1 story (`evcertificate_install_multiple`): the answer for an EV
  with more than one contract has no `remainingContracts`.
- OCPP 2.1, 4 stories: it rejects the charging needs of ISO 15118-20, which have
  no `acChargingParameters` and no `dcChargingParameters`.
- OCPP 2.1, 1 story (`evneeds_dynamiccontrol_noprofile`): it has no way to say
  that an EV gets no charging profile.
- OCPP 2.1, 1 story (`evneeds_renegotiated_again`): it takes the limit of the
  running profile as the highest limit for a new one, and rejects the needs of
  the EV.
- OCPP 2.1, 1 story (`evschedule_exceeding_renegotiated`): it accepts a schedule
  of the EV that is above the limit.
- OCPP 2.1, 6 stories: it does not know the id token of a payment at the
  terminal of the station, and answers `Unknown`.
- OCPP 2.1, 1 story (`prepaid_balance_accepted`): it repeats the limit of a
  prepaid card in a later answer of the transaction.
- OCPP 2.1, 1 story (`securityprofile_upgrade_accepted`): it still accepts a
  station with its old security profile after an upgrade.
- OCPP 2.1, 1 story (`tariff_driver_received`): it gives the tariff of a driver
  an id of its own, not the one of the operator.
- OCPP 2.1, 1 story (`transactionlimit_cost_csms`): the answer to a transaction
  event has no `totalCost`.
- OCPP 2.1, 2 stories (`transactionlimit_energy_csms`,
  `transactionlimit_time_csms`): the operator can limit only the cost of a
  transaction.
- OCPP 2.1, 3 stories (`v2x_centralsetpoint_accepted`, `v2x_idle_evsesleep`,
  `v2x_localfrequency_transaction`): the answer to Authorize has no
  `allowedEnergyTransfer`.
- OCPP 2.1, 2 stories (`v2x_chargingonly_upgraded`, `v2x_needs_notallowed`): it
  has no list of the energy transfer modes of a driver.
- OCPP 2.1, 4 stories: its API refuses a charging profile without `limit`, which
  OCPP 2.1 allows.

### EV Supervision Lite

- OCPP 1.6, 1 story (`station_password_update_accepted`): after a change of the
  password, it expects the text of the hexadecimal digits, not the bytes that
  they stand for.
- OCPP 1.6, 1 story (`station_securityprofile_upgrade_accepted`): it still
  accepts a station with its old security profile after an upgrade.
- OCPP 2.0.1, 2 stories (`cacertificate_install_moroot`,
  `cacertificate_list_moroot`): it installs the V2G root together with each
  other root.
- OCPP 2.0.1, 1 story (`chargingstation_boot_messages_refused`): it has no
  `SecurityError` for a station that it has rejected.
- OCPP 2.0.1, 1 story (`contract_certificate_accepted`): it asks the OCSP
  responder about one certificate of the chain only.
- OCPP 2.0.1, 1 story (`cost_total_accepted`): the end of a transaction has no
  `totalCost`.
- OCPP 2.0.1, 1 story (`evschedule_exceeding_renegotiated`): it accepts a
  schedule of the EV that is above the limit.
- OCPP 2.0.1, 3 stories (`reservation_connectortype_accepted`,
  `reservation_station_accepted`, `reservation_station_full`): it stops sending
  commands after a reservation without an EVSE, so the adapter does not ask for
  one.
- OCPP 2.0.1, 1 story (`securityprofile_upgrade_accepted`): it still accepts a
  station with its old security profile after an upgrade.
- OCPP 2.0.1, 1 story (`variablemonitor_clear_split`): it does not split a
  ClearVariableMonitoring at the limit of the station.

### SteVe

- OCPP 1.6, 1 story (`datatransfer_vendor_unknown`): the answer to a
  DataTransfer of an unknown vendor has another status than `UnknownVendorId`.
- OCPP 1.6, 1 story (`station_subprotocol_negotiated`): it refuses a connection
  that offers only an unknown subprotocol. The specification asks for a
  handshake without a subprotocol, after which the CSMS closes the connection.

### Eveys

- OCPP 1.6, 1 story (`certificate_delete_accepted`): it cannot send
  DeleteCertificate.
- OCPP 1.6, 3 stories (`certificate_renew_accepted`,
  `certificate_renew_rejected`, `station_clientcertificate_accepted`): it takes
  no client certificate.
- OCPP 1.6, 2 stories (`chargingprofile_clear_accepted`,
  `transaction_remotestart_chargingprofile_accepted`): it cannot use stack level
  0 in a charging profile.
- OCPP 1.6, 1 story (`station_securityprofile_upgrade_accepted`): it still
  accepts a station with its old security profile after an upgrade.
- OCPP 1.6, 1 story (`station_subprotocol_negotiated`): it refuses a connection
  that offers only an unknown subprotocol. The specification asks for a
  handshake without a subprotocol, after which the CSMS closes the connection.

### OCPP CS

- OCPP 1.6, 4 stories: it accepts every id token.
- OCPP 1.6, 7 stories: it lacks the messages of the Security Whitepaper.
- OCPP 1.6, 7 stories: it has no security profiles.
- OCPP 1.6, 1 story (`datatransfer_vendor_unknown`): the answer to a
  DataTransfer of an unknown vendor has another status than `UnknownVendorId`.
- OCPP 1.6, 3 stories (`diagnostics_upload_accepted`,
  `diagnostics_upload_failed`, `trigger_message_accepted`): it lacks
  DiagnosticsStatusNotification.
- OCPP 1.6, 1 story (`station_subprotocol_negotiated`): it selects a subprotocol
  that it does not know.
- OCPP 1.6, 1 story (`transaction_reservation_parentidtag_accepted`): an id
  token has no group.
- OCPP 2.0.1, 12 stories: it has no security profiles.
- OCPP 2.0.1, 98 stories: it lacks a message that the story needs, for example
  for display messages or charging profiles.
- OCPP 2.0.1, 73 stories: it lacks NotifyEvent.
- OCPP 2.0.1, 1 story (`chargingstation_subprotocol_negotiated`): it selects a
  subprotocol that it does not know.
- OCPP 2.0.1, 1 story (`datatransfer_vendor_refused`): the answer to a
  DataTransfer of an unknown vendor has another status than `UnknownVendorId`.
- OCPP 2.0.1, 4 stories: it accepts every id token.
- OCPP 2.0.1, 6 stories: an id token has no group.
- OCPP 2.0.1, 4 stories: it lacks the messages of the Security Whitepaper.

### OpenCPO Core

- OCPP 1.6, 4 stories: it lacks SecurityEventNotification and
  LogStatusNotification.
- OCPP 1.6, 7 stories: it has no security profiles.
- OCPP 1.6, 1 story (`datatransfer_vendor_unknown`): the answer to a
  DataTransfer of an unknown vendor has another status than `UnknownVendorId`.
- OCPP 1.6, 1 story (`station_subprotocol_negotiated`): it refuses a connection
  that offers only an unknown subprotocol. The specification asks for a
  handshake without a subprotocol, after which the CSMS closes the connection.
- OCPP 1.6, 1 story (`transaction_offlinestart_deauthorized`): it accepts an
  unknown id token in StartTransaction.
- OCPP 1.6, 1 story (`transaction_reservation_parentidtag_accepted`): an id
  token has no group.
- OCPP 2.0.1, 211 stories: the answer to a StatusNotification is an
  InternalError, so the boot story fails. Almost every other story needs it.
- OCPP 2.0.1, 11 stories: it has no security profiles.
- OCPP 2.0.1, 3 stories (`chargingstation_boot_messages_refused`,
  `chargingstation_boot_pending`, `chargingstation_boot_triggered`): it accepts
  each station, so a boot has no other answer.
- OCPP 2.0.1, 1 story (`chargingstation_subprotocol_negotiated`): it refuses a
  connection that offers only an unknown subprotocol. The specification asks for
  a handshake without a subprotocol, after which the CSMS closes the connection.

### nano-csms

- OCPP 1.6, 4 stories: it accepts every id token.
- OCPP 1.6, 7 stories: it lacks the messages of the Security Whitepaper.
- OCPP 1.6, 7 stories: it has no security profiles.
- OCPP 1.6, 1 story (`transaction_reservation_parentidtag_accepted`): an id
  token has no group.
