// Command homeassistant-adapter serves the Octane control contract for the OCPP
// integration of Home Assistant.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - HOMEASSISTANT_URL: the address of Home Assistant.
//     Default "http://homeassistant:8123".
//   - HOMEASSISTANT_TOKEN: a long-lived access token of an administrator.
//     Required.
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
	"github.com/evcorehq/octaneadapters/homeassistant"
)

const (
	defaultURL = "http://homeassistant:8123" //nolint:revive // test network
	// stateWait stays below the 10 seconds that Octane gives a control call.
	stateWait      = 6 * time.Second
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
		logger.Error("homeassistant-adapter stopped", "error", err)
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
	target, err := homeassistant.New(homeassistant.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		Logger:    logger,
		URL:       cmp.Or(getenv("HOMEASSISTANT_URL"), defaultURL),
		Token:     getenv("HOMEASSISTANT_TOKEN"),
		StateWait: stateWait,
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
