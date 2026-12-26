// Package octaneadapters is the root of the module that holds the control
// adapters of Octane, and the SDK to write one. It exports nothing.
//
// Octane tests a Central System (CSMS) against the OCPP spec. Some of its
// stories need an operator step, such as provisioning an id token or asking
// the CSMS to send a command. A control adapter does that step through the
// public API of one CSMS. It serves the control contract, the HTTP requests
// that Octane sends to every adapter.
//
// The SDK is package control. The module is unfinished: more
// adapters come next, one package for each CSMS. Package citrineos is the
// first.
//
// Package lab plays the other parties that some stories need, such as an OCSP
// responder.
package octaneadapters
