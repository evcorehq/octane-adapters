// Command evserverlite-adapter serves the Octane control contract for EV
// Supervision Lite (codetics-software/ev-server-lite).
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - EVSERVERLITE_URL: the address of the server, without /api/v1.
//     Default "http://ev-server:8080".
//   - EVSERVERLITE_TENANT: the short name of the workspace, BOOTSTRAP_TENANT of
//     the server. Default "codetics".
//   - EVSERVERLITE_EMAIL and EVSERVERLITE_PASSWORD: an administrator, such as
//     BOOTSTRAP_EMAIL and BOOTSTRAP_PASSWORD of the server. Required.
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
	"github.com/evcorehq/octaneadapters/evserverlite"
)

const (
	defaultURL     = "http://ev-server:8080" //nolint:revive // test network
	defaultTenant  = "codetics"
	requestTimeout = 30 * time.Second
	// idleTimeout is shorter than the 60 seconds after which the server closes
	// an idle connection. A request on a closed connection fails with EOF.
	idleTimeout = 30 * time.Second
	exitFailure = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("evserverlite-adapter stopped", "error", err)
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
	target, err := evserverlite.New(evserverlite.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
			//nolint:exhaustruct_v5 // defaults are wanted
			Transport: &http.Transport{
				Proxy:           http.ProxyFromEnvironment,
				IdleConnTimeout: idleTimeout,
			},
		},
		CommandDone: logCommand(logger),
		URL:         cmp.Or(getenv("EVSERVERLITE_URL"), defaultURL),
		Tenant:      cmp.Or(getenv("EVSERVERLITE_TENANT"), defaultTenant),
		Email:       getenv("EVSERVERLITE_EMAIL"),
		Password:    getenv("EVSERVERLITE_PASSWORD"),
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

func logCommand(logger *slog.Logger) func(string, string, error) {
	return func(stationID, action string, err error) {
		logger.Info("command finished", "station", stationID,
			"action", action, "error", err)
	}
}
