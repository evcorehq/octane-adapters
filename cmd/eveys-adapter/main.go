// Command eveys-adapter serves the Octane control contract for the gateway of
// Eveys (eveys-mobility/OCPP). It is the backend of the gateway too, which
// decides about stations and id tokens.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - EVEYS_URL: the address of the REST API of the gateway.
//     Default "http://eveys:8080".
//   - EVEYS_TOKEN: one of the tokens in EVEYS_OCPP_REST_INBOUND_TOKENS of the
//     gateway. Required.
//   - EVEYS_BACKEND_LISTEN_ADDRESS: the address of the backend. Default
//     ":8101". EVEYS_OCPP_BACKEND_BASE_URL of the gateway is this address with
//     the path /api/eveys.
//   - EVEYS_BACKEND_TOKEN: the value of EVEYS_OCPP_BACKEND_TOKEN of the
//     gateway. Required.
//
// It keeps the stations and the id tokens in memory: after a restart, the
// operator steps must run again.
//
// It logs one line per request with log/slog, and stops on SIGINT or
// SIGTERM.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/eveys"
)

const (
	defaultURL        = "http://eveys:8080" //nolint:revive // test network
	defaultBackend    = ":8101"
	requestTimeout    = 90 * time.Second
	readHeaderTimeout = 10 * time.Second
	exitFailure       = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("eveys-adapter stopped", "error", err)
		os.Exit(exitFailure)
	}
}

// run serves the contract and the backend until ctx ends. When ready is not
// nil, run calls it with the listen address of the contract.
func run(
	ctx context.Context,
	getenv func(string) string,
	logger *slog.Logger,
	ready func(address string),
) error {
	target, err := eveys.New(eveys.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone:  logCommand(logger),
		URL:          cmp.Or(getenv("EVEYS_URL"), defaultURL),
		Token:        getenv("EVEYS_TOKEN"),
		BackendToken: getenv("EVEYS_BACKEND_TOKEN"),
	})
	if err != nil {
		return fmt.Errorf("configure the gateway: %w", err)
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp",
		cmp.Or(getenv("EVEYS_BACKEND_LISTEN_ADDRESS"), defaultBackend))
	if err != nil {
		return fmt.Errorf("listen for the gateway: %w", err)
	}

	backend := &http.Server{ //nolint:exhaustruct_v5 // defaults are wanted
		Handler:           target.Backend(),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	logger.Info("serving the backend", "address", listener.Addr().String())

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	go func() { cancel(backend.Serve(listener)) }()

	err = control.Run(ctx, target, control.RunOptions{
		Getenv: getenv, Logger: logger, Ready: ready,
	})

	err = errors.Join(err, backendError(ctx), backend.Close())
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// backendError returns why the backend stopped, or nil when it did not stop
// by itself.
func backendError(ctx context.Context) error {
	err := context.Cause(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}

	return err //nolint:wrapcheck // run adds what it did
}

// logCommand logs the outcome of a command that outlived its control call.
func logCommand(logger *slog.Logger) func(string, string, error) {
	return func(stationID, action string, err error) {
		logger.Info("command finished", "station", stationID,
			"action", action, "error", err)
	}
}
