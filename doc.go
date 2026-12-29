// Package octaneadapters is the root of the module that holds the control
// adapters of Octane, and the SDK to write one. It exports nothing.
//
// Octane tests a Central System (CSMS) against the OCPP spec. Some of its
// stories need an operator step, such as provisioning an id token or asking
// the CSMS to send a command. A control adapter does that step through the
// public API of one CSMS. It serves the control contract, the HTTP requests
// that Octane sends to every adapter.
//
// # The packages
//
//   - [github.com/evcorehq/octaneadapters/control] is the SDK. It serves the
//     control contract for any CSMS.
//   - [github.com/evcorehq/octaneadapters/template] is the start of an adapter
//     for another CSMS. Copy it, and follow docs/write-an-adapter.md.
//   - [github.com/evcorehq/octaneadapters/citrineos],
//     [github.com/evcorehq/octaneadapters/chargerocpp],
//     [github.com/evcorehq/octaneadapters/codetics],
//     [github.com/evcorehq/octaneadapters/dallmann],
//     [github.com/evcorehq/octaneadapters/eveys],
//     [github.com/evcorehq/octaneadapters/evserverlite],
//     [github.com/evcorehq/octaneadapters/evtivity],
//     [github.com/evcorehq/octaneadapters/homeassistant],
//     [github.com/evcorehq/octaneadapters/iobroker],
//     [github.com/evcorehq/octaneadapters/nanocsms],
//     [github.com/evcorehq/octaneadapters/ocppcs],
//     [github.com/evcorehq/octaneadapters/ocppmanager],
//     [github.com/evcorehq/octaneadapters/opencpo],
//     [github.com/evcorehq/octaneadapters/savekar] and
//     [github.com/evcorehq/octaneadapters/steve] are the adapters. Each has a
//     program in cmd, such as cmd/steve-adapter.
//   - [github.com/evcorehq/octaneadapters/lab] plays the other parties that
//     some stories need, such as an OCSP responder.
//
// The adapter of the EVCore engine is in
// [github.com/evcorehq/ocpp-conformance].
package octaneadapters
