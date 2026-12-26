package control

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	defaultListenAddress = ":8100"
	readHeaderTimeout    = 10 * time.Second
	shutdownTimeout      = 10 * time.Second
	// servedBuffer lets Serve return after Run stopped reading.
	servedBuffer = 1
)

// RunOptions is what [Run] needs from the program around it.
type RunOptions struct {
	// Getenv reads a setting, as [os.Getenv] does.
	Getenv func(name string) string
	// Logger gets one line for each request. It never gets a header, so the
	// bearer token stays out of the log.
	Logger *slog.Logger
	// Ready is called once with the listen address, when Run listens. It may
	// be nil.
	Ready func(address string)
}

// Run serves the control contract with target until ctx ends. It then waits
// for the running requests, up to 10 seconds, and returns nil. It reads two
// settings:
//
//   - CONTROL_LISTEN_ADDRESS: the address of the contract. Default ":8100".
//   - CONTROL_TOKEN: the bearer token that callers must send. Default empty:
//     no token.
func Run(ctx context.Context, target Target, options RunOptions) error {
	address := cmp.Or(
		options.Getenv("CONTROL_LISTEN_ADDRESS"), defaultListenAddress)

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	handler := NewHandler(target, options.Getenv("CONTROL_TOKEN"))
	server := &http.Server{ //nolint:exhaustruct_v5 // defaults are wanted
		Handler:           logRequests(options.Logger, handler),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	options.Logger.Info("serving the control contract",
		"address", listener.Addr().String())

	if options.Ready != nil {
		options.Ready(listener.Addr().String())
	}

	served := make(chan error, servedBuffer)

	go func() { served <- server.Serve(listener) }()

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	return shutdown(ctx, server, served)
}

// shutdown stops the server and waits for Serve to return.
func shutdown(
	ctx context.Context,
	server *http.Server,
	served <-chan error,
) error {
	shutdownCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	err := server.Shutdown(shutdownCtx)
	if err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	err = <-served
	if !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

type statusRecorder struct {
	http.ResponseWriter

	status int
}

func (rec *statusRecorder) WriteHeader(status int) {
	rec.status = status
	rec.ResponseWriter.WriteHeader(status)
}

// logRequests logs method, path and answer status of every request.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(
		func(writer http.ResponseWriter, req *http.Request) {
			rec := &statusRecorder{
				ResponseWriter: writer,
				status:         http.StatusOK,
			}
			next.ServeHTTP(rec, req)
			logger.Info("request", "method", req.Method,
				"path", req.URL.Path, "status", rec.status)
		},
	)
}
