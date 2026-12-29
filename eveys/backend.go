package eveys

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"

	"github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/octaneadapters/control"
)

// equal is what ConstantTimeCompare returns for equal values.
const equal = 1

// invalid is the status of an id token that no step has set.
const invalid = "Invalid"

// question is a request of the gateway. Each endpoint uses some of the fields.
//
//nolint:tagliatelle // the names of the API
type question struct {
	// Vendor is the vendor in the BootNotification. It is nil when the
	// gateway asks whether to admit a new station.
	Vendor    *string `json:"vendor"`
	StationID string  `json:"cp_id"`
	IDTag     string  `json:"id_tag"`
	// TransactionID is the number that the gateway gave the transaction.
	TransactionID int `json:"transaction_id"`
}

// envelope is the form of each answer.
type envelope struct {
	Data    any  `json:"data"`
	Success bool `json:"success"`
}

// registration is the answer for a station.
//
//nolint:tagliatelle // the names of the API
type registration struct {
	Interval  *int   `json:"heartbeat_interval_seconds,omitempty"`
	StationID string `json:"cp_id"`
	Status    string `json:"registration_status"`
}

// decision is the answer for an id token.
//
//nolint:tagliatelle // the names of the API
type decision struct {
	IDTag         string    `json:"id_tag"`
	Info          idTagInfo `json:"id_tag_info"`
	TransactionID int       `json:"transaction_id"`
}

// idTagInfo is IdTagInfo of OCPP 1.6.
//
//nolint:tagliatelle // the names of the API
type idTagInfo struct {
	ExpiryDate  *ocpp16types.DateTime `json:"expiry_date"`
	ParentIDTag string                `json:"parent_id_tag"`
	Status      string                `json:"status"`
}

// Backend returns the handler that answers the questions of the gateway. Its
// address, with the path /api/eveys, is the setting EVEYS_OCPP_BACKEND_BASE_URL
// of the gateway.
func (t *Target) Backend() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/eveys/charge-points/register",
		t.answer(t.decideStation))
	mux.HandleFunc("POST /api/eveys/authorize", t.answer(t.decideToken))
	mux.HandleFunc("POST /api/eveys/sessions/open", t.answer(t.decideToken))
	mux.HandleFunc("POST /api/eveys/sessions/close", t.answer(t.decideToken))

	return mux
}

// answer reads a question of the gateway and sends what decide returns.
func (t *Target) answer(decide func(question) any) http.HandlerFunc {
	want := []byte("Bearer " + t.cfg.BackendToken)

	return func(writer http.ResponseWriter, req *http.Request) {
		got := []byte(req.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != equal {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		var asked question

		err := json.NewDecoder(
			io.LimitReader(req.Body, maxBodyBytes)).Decode(&asked)
		if err != nil {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

		writer.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(writer).Encode(
			envelope{Data: decide(asked), Success: true})
	}
}

// acceptedBoot is the BootNotification answer of a new station.
func acceptedBoot() control.BootNotification {
	return control.BootNotification{
		Status: ocpp16types.RegistrationStatusAccepted, Interval: nil,
	}
}

// decideStation answers for a station. The gateway admits a new station only
// with the status Accepted. So the answer of the station waits for the
// BootNotification, which has a vendor.
func (t *Target) decideStation(asked question) any {
	t.mu.Lock()
	defer t.mu.Unlock()

	boot, known := t.stations[asked.StationID]
	if !known {
		boot = control.BootNotification{
			Status: ocpp16types.RegistrationStatusRejected, Interval: nil,
		}
	} else if asked.Vendor == nil {
		boot = acceptedBoot()
	}

	return registration{
		Interval: boot.Interval, StationID: asked.StationID,
		Status: boot.Status.String(),
	}
}

// decideToken answers for an id token.
func (t *Target) decideToken(asked question) any {
	t.mu.Lock()
	defer t.mu.Unlock()

	info := idTagInfo{Status: invalid, ParentIDTag: "", ExpiryDate: nil}

	token, known := t.tokens[asked.IDTag]
	if known {
		info = idTagInfo{
			Status: token.Status, ParentIDTag: token.GroupID,
			ExpiryDate: token.ExpiryDate,
		}
	}

	return decision{
		IDTag: asked.IDTag, Info: info, TransactionID: asked.TransactionID,
	}
}
