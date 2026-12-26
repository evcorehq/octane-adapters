package codetics

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/evcorehq/octane-adapters/control"
)

// transactionLimit is a TransactionLimitType of OCPP 2.1.
type transactionLimit struct {
	MaxCost   json.Number `json:"maxCost"`
	MaxEnergy json.Number `json:"maxEnergy"`
	MaxTime   json.Number `json:"maxTime"`
	MaxSoC    json.Number `json:"maxSoC"`
}

// limits is a transactionLimit with the names of the API.
//
//nolint:tagliatelle // the names of the API
type limits struct {
	MaxCost   json.Number `json:"max_cost,omitempty"`
	MaxEnergy json.Number `json:"max_energy,omitempty"`
	MaxTime   json.Number `json:"max_time,omitempty"`
	MaxSoC    json.Number `json:"max_soc,omitempty"`
}

// LimitTransaction limits the running transaction of the station. Without one,
// it limits the next transaction, on any EVSE.
func (t *Target) LimitTransaction(
	ctx context.Context,
	stationID string,
	limit json.RawMessage,
) error {
	var wanted transactionLimit

	err := decodeKnown(limit, &wanted)
	if err != nil {
		return fmt.Errorf("limit of a transaction: %w", err)
	}

	var running []struct {
		ID json.Number `json:"id"`
	}

	err = t.send(ctx, http.MethodGet,
		stationPath(stationID)+"/transactions?active=true&limit=1", nil,
		&running)
	if err != nil {
		return err
	}

	path := stationPath(stationID) + "/transaction-limits"
	for _, transaction := range running {
		path = "/transactions/" + transaction.ID.String() + "/limits"
	}

	return t.send(ctx, http.MethodPut, path, limits(wanted), nil)
}

// decodeKnown decodes a JSON object into target. A member that target does not
// have is one that the CSMS has no place for.
func decodeKnown(content json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(target)
	if err != nil {
		return fmt.Errorf("%w: %w", control.ErrNotSupported, err)
	}

	return nil
}
