// Command dallmann-adapter serves the Octane control contract for OCPP.Core
// 1.10.0 of dallmann consulting.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - DALLMANN_SERVER_URL: OCPP.Core.Server. Default
//     "http://ocpp-core:8081".
//   - DALLMANN_API_KEY: ApiKey of OCPP.Core.Server.
//   - DALLMANN_MANAGEMENT_URL: OCPP.Core.Management. Default
//     "http://ocpp-core:8082".
//   - DALLMANN_USER and DALLMANN_PASSWORD: an administrator of the management.
//     DALLMANN_USER is "admin" by default.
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

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/dallmann"
)

const (
	defaultServer     = "http://ocpp-core:8081" //nolint:revive // test network
	defaultManagement = "http://ocpp-core:8082" //nolint:revive // test network
	defaultUser       = "admin"
	requestTimeout    = 90 * time.Second
	exitFailure       = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("dallmann-adapter stopped", "error", err)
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
	target, err := dallmann.New(dallmann.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone: logCommand(logger),
		ServerURL:   cmp.Or(getenv("DALLMANN_SERVER_URL"), defaultServer),
		APIKey:      getenv("DALLMANN_API_KEY"),
		ManagementURL: cmp.Or(
			getenv("DALLMANN_MANAGEMENT_URL"), defaultManagement),
		User:     cmp.Or(getenv("DALLMANN_USER"), defaultUser),
		Password: getenv("DALLMANN_PASSWORD"),
	})
	if err != nil {
		return fmt.Errorf("configure OCPP.Core: %w", err)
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
