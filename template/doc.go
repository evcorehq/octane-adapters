// Package template is the start of a control adapter for your CSMS. Copy it
// together with cmd/template-adapter, and follow docs/write-an-adapter.md.
//
// It talks to a CSMS that does not exist, with a small REST API:
//
//   - PUT /stations/{id} makes a station known.
//   - PUT /tokens/{id} stores an id token.
//   - POST /stations/{id}/commands/{action} sends a command, and answers when
//     the station has answered.
//
// Each comment that starts with "Adapt" marks a place to change. The
// operations that this CSMS has no API for come from
// [github.com/evcorehq/octane-adapters/control.Unsupported].
package template
