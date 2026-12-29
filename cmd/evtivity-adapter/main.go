// Command evtivity-adapter serves the Octane control contract for EVtivity
// CSMS 0.1.56.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the control contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - EVTIVITY_API_URL: the EVtivity REST API. Default "http://api:7102".
//   - EVTIVITY_EMAIL and EVTIVITY_PASSWORD: the operator to sign in as.
//     Required. The operator needs all permissions.
//   - EVTIVITY_CA_CERT_FILE and EVTIVITY_CA_KEY_FILE: the PEM files of the CA
//     with which the operator signs the certificate requests of the stations.
//     Default empty: the operator signs none.
//
// It logs one line per request with log/slog, and stops on SIGINT or
// SIGTERM.
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/octaneadapters/control"
	"github.com/evcorehq/octaneadapters/evtivity"
)

const (
	defaultAPIURL  = "http://api:7102" //nolint:revive // local test network
	requestTimeout = 60 * time.Second
	exitFailure    = 1
	errorKey       = "error"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("evtivity-adapter stopped", errorKey, err)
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
	target, err := evtivity.New(evtivity.Config{
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		CommandDone: logCommand(logger),
		APIURL:      cmp.Or(getenv("EVTIVITY_API_URL"), defaultAPIURL),
		Email:       getenv("EVTIVITY_EMAIL"),
		Password:    getenv("EVTIVITY_PASSWORD"),
	})
	if err != nil {
		return fmt.Errorf("configure EVtivity: %w", err)
	}

	err = signRequests(ctx, target, getenv, logger)
	if err != nil {
		return err
	}

	err = control.Run(ctx, target, control.RunOptions{
		Getenv: getenv, Logger: logger, Ready: ready,
	})
	if err != nil {
		return fmt.Errorf("control contract: %w", err)
	}

	return nil
}

// signRequests signs the certificate requests of the stations in the
// background, when the environment names a CA.
func signRequests(
	ctx context.Context,
	target *evtivity.Target,
	getenv func(string) string,
	logger *slog.Logger,
) error {
	certFile := getenv("EVTIVITY_CA_CERT_FILE")
	keyFile := getenv("EVTIVITY_CA_KEY_FILE")

	if certFile == "" && keyFile == "" {
		return nil
	}

	ca, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return fmt.Errorf("read the CA: %w", err)
	}

	go target.SignRequests(ctx, &ca, func(err error) {
		logger.Warn("sign the certificate requests", errorKey, err)
	})

	return nil
}

// logCommand logs the outcome of a command that outlived its control call.
func logCommand(logger *slog.Logger) func(string, string, error) {
	return func(stationID, action string, err error) {
		logger.Info("command finished", "station", stationID,
			"action", action, errorKey, err)
	}
}
