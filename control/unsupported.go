package control

import (
	"context"
	"encoding/json"
	"fmt"
)

// Unsupported is a [Target] that supports nothing: each method returns
// [ErrNotSupported], and Octane then skips the stories that need the
// operation. Embed it in your own Target and write only the methods that your
// CSMS has an API for. A Target that embeds it also still compiles when the
// contract gets a new operation.
type Unsupported struct{}

// RegisterStation returns [ErrNotSupported].
func (Unsupported) RegisterStation(context.Context, string, Station) error {
	return notSupported("register a station")
}

// SetBootNotification returns [ErrNotSupported].
func (Unsupported) SetBootNotification(
	context.Context, string, BootNotification,
) error {
	return notSupported("set the BootNotification answer")
}

// ProvisionIDToken returns [ErrNotSupported].
func (Unsupported) ProvisionIDToken(context.Context, string, IDToken) error {
	return notSupported("provision an id token")
}

// SendCommand returns [ErrNotSupported].
func (Unsupported) SendCommand(
	context.Context, string, string, json.RawMessage,
) error {
	return notSupported("send a command")
}

// LimitTransaction returns [ErrNotSupported].
func (Unsupported) LimitTransaction(
	context.Context, string, json.RawMessage,
) error {
	return notSupported("limit a transaction")
}

// ProvideChargingProfiles returns [ErrNotSupported].
func (Unsupported) ProvideChargingProfiles(
	context.Context, string, bool,
) error {
	return notSupported("provide charging profiles")
}

// Pay returns [ErrNotSupported].
func (Unsupported) Pay(context.Context, string, json.RawMessage) error {
	return notSupported("pay at a terminal")
}

// ScanQRCode returns [ErrNotSupported].
func (Unsupported) ScanQRCode(context.Context, string, QRCode) error {
	return notSupported("scan a QR code")
}

func notSupported(operation string) error {
	return fmt.Errorf("%w: this adapter cannot %s", ErrNotSupported, operation)
}
