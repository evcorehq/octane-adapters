// Command citrineos-adapter serves the Octane control contract for
// CitrineOS v2.1.0.
//
// It reads its settings from the environment:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the contract.
//     Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send.
//     Default empty: no token.
//   - CITRINEOS_API_URL: the CitrineOS REST API.
//     Default "http://citrine:8080".
//   - CITRINEOS_GRAPHQL_URL: the CitrineOS GraphQL API.
//     Default "http://graphql-engine:8080/v1/graphql".
//   - CITRINEOS_GRAPHQL_ADMIN_SECRET: the Hasura admin secret.
//     Default empty: none.
//   - CITRINEOS_TENANT_ID: the CitrineOS tenant. Default "1".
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
	"strconv"
	"syscall"
	"time"

	"github.com/evcorehq/octane-adapters/citrineos"
	"github.com/evcorehq/octane-adapters/control"
)

const (
	defaultAPIURL     = "http://citrine:8080"                   //nolint:revive // local test network
	defaultGraphQLURL = "http://graphql-engine:8080/v1/graphql" //nolint:revive // local test network
	defaultTenantID   = "1"

	requestTimeout = 30 * time.Second
	exitFailure    = 1
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("citrineos-adapter stopped", "error", err)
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
	target, err := newTarget(getenv)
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

// newTarget builds the CitrineOS target from the settings.
func newTarget(getenv func(string) string) (*citrineos.Target, error) {
	tenant, err := strconv.Atoi(
		cmp.Or(getenv("CITRINEOS_TENANT_ID"), defaultTenantID))
	if err != nil {
		return nil, fmt.Errorf("CITRINEOS_TENANT_ID: %w", err)
	}

	target, err := citrineos.New(citrineos.Config{
		APIURL: cmp.Or(getenv("CITRINEOS_API_URL"), defaultAPIURL),
		GraphQLURL: cmp.Or(
			getenv("CITRINEOS_GRAPHQL_URL"), defaultGraphQLURL),
		GraphQLAdminSecret: getenv("CITRINEOS_GRAPHQL_ADMIN_SECRET"),
		TenantID:           tenant,
		HTTPClient: &http.Client{ //nolint:exhaustruct_v5 // defaults are wanted
			Timeout: requestTimeout,
		},
		Now: nil,
	})
	if err != nil {
		return nil, fmt.Errorf("configure CitrineOS: %w", err)
	}

	return target, nil
}
