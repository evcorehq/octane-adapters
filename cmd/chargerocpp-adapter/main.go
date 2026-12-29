// Command chargerocpp-adapter serves the Octane control contract for the CSMS
// of Charger-OCPP (Cyb0rg42/Charger-OCPP).
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - CHARGEROCPP_URL: the address of the web pages.
//     Default "http://charger-ocpp:9100".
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

	"github.com/evcorehq/octaneadapters/chargerocpp"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	defaultURL     = "http://charger-ocpp:9100" //nolint:revive // test network
	requestTimeout = 90 * time.Second
	exitFailure    = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("chargerocpp-adapter stopped", "error", err)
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
	target, err := chargerocpp.New(chargerocpp.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone: logCommand(logger),
		URL:         cmp.Or(getenv("CHARGEROCPP_URL"), defaultURL),
	})
	if err != nil {
		return fmt.Errorf("configure the CSMS: %w", err)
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
