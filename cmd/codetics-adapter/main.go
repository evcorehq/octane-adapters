// Command codetics-adapter serves the Octane control contract for Codetics OCPP
// 1.0.0.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - CODETICS_API_URL: the address of the HTTP API, without /api/v1. Default
//     "http://codetics:8080".
//   - CODETICS_API_TOKEN: API_TOKEN of the CSMS. Default empty: no token.
//   - CODETICS_COST_MODE: how each station shows the cost: None, Central or
//     Local. Default empty: the CSMS decides.
//
// It logs one line per request with log/slog, and stops on SIGINT or
// SIGTERM.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/octane-adapters/codetics"
	"github.com/evcorehq/octane-adapters/control"
)

const (
	defaultURL     = "http://codetics:8080" //nolint:revive // test network
	requestTimeout = 60 * time.Second
	exitFailure    = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("codetics-adapter stopped", "error", err)
		os.Exit(exitFailure)
	}
}

// run serves the contract until ctx ends. When ready is not nil, run calls
// it with the listen address.
func run(
	ctx context.Context,
	getenv func(string) string,
	logger *slog.Logger,
	ready func(address string),
) error {
	target, err := codetics.New(codetics.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone: logCommand(logger),
		APIURL:      cmp.Or(getenv("CODETICS_API_URL"), defaultURL),
		APIToken:    getenv("CODETICS_API_TOKEN"),
		CostMode:    getenv("CODETICS_COST_MODE"),
	})
	if err != nil {
		return fmt.Errorf("configure Codetics OCPP: %w", err)
	}

	err = control.Run(ctx, target, control.RunOptions{
		Getenv: getenv, Logger: logger, Ready: ready,
	})
	if err != nil {
		return fmt.Errorf("control contract: %w", err)
	}

	return nil
}

// logCommand logs the outcome of a command that outlived its control call.
func logCommand(logger *slog.Logger) func(string, string, error) {
	return func(stationID, action string, err error) {
		logger.Info("command finished", "station", stationID,
			"action", action, "error", err)
	}
}
