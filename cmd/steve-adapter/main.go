// Command steve-adapter serves the Octane control contract for SteVe 3.15.0.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - STEVE_URL: SteVe with its context path. Default
//     "http://steve:8180/steve".
//   - STEVE_USER and STEVE_PASSWORD: the user of the web pages, auth.user and
//     auth.password of SteVe. STEVE_USER is "admin" by default.
//   - STEVE_API_PASSWORD: the password of that user for the REST API,
//     webapi.value of SteVe.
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

	"github.com/evcorehq/octane-adapters/control"
	"github.com/evcorehq/octane-adapters/steve"
)

const (
	defaultURL     = "http://steve:8180/steve" //nolint:revive // test network
	defaultUser    = "admin"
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
		logger.Error("steve-adapter stopped", "error", err)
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
	target, err := steve.New(steve.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone: logCommand(logger),
		URL:         cmp.Or(getenv("STEVE_URL"), defaultURL),
		User:        cmp.Or(getenv("STEVE_USER"), defaultUser),
		Password:    getenv("STEVE_PASSWORD"),
		APIPassword: getenv("STEVE_API_PASSWORD"),
	})
	if err != nil {
		return fmt.Errorf("configure SteVe: %w", err)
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
