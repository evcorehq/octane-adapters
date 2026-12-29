// Command iobroker-adapter serves the Octane control contract for
// ioBroker.ocpp.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - IOBROKER_URL: the address of ioBroker.simple-api.
//     Default "http://iobroker:8087".
//   - IOBROKER_INSTANCE: the instance of ioBroker.ocpp. Default "ocpp.0".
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
	"github.com/evcorehq/octaneadapters/iobroker"
)

const (
	defaultURL      = "http://iobroker:8087" //nolint:revive // test network
	defaultInstance = "ocpp.0"
	// stateWait stays below the 10 seconds that Octane gives a control call.
	stateWait      = 8 * time.Second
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
		logger.Error("iobroker-adapter stopped", "error", err)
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
	target, err := iobroker.New(iobroker.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		URL:       cmp.Or(getenv("IOBROKER_URL"), defaultURL),
		Instance:  cmp.Or(getenv("IOBROKER_INSTANCE"), defaultInstance),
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
