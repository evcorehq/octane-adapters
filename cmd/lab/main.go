// Command lab runs the parties that some Octane stories need next to the
// CSMS: a contract certificate provider, the OCSP responder of its
// certificates, a log server, and a service that checks VAT numbers, over HTTP
// and HTTPS (package lab).
//
// It reads its settings from the environment:
//
//   - LAB_LISTEN_ADDRESS: the address of the contract certificate provider
//     (POST /token and what its documentation lists), of the OCSP responder
//     (POST /ocsp, GET /ocsp/requests), of the log server (/logs/), of the
//     check of VAT numbers and of the values (GET /values.json).
//     Default ":8110".
//   - LAB_TLS_LISTEN_ADDRESS: the address of the log server with TLS.
//     Default ":8111".
//   - LAB_RESPONDER_URL: the address of the OCSP responder for the CSMS.
//     Default "http://localhost:8110/ocsp".
//   - LAB_HOST, LAB_TLS_HOST: the host and port of the lab for the stations,
//     which run in Octane. Default "localhost:8110" and "localhost:8111".
//   - LAB_V2G_CA_CERT_FILE, LAB_V2G_CA_KEY_FILE: the V2G root of the
//     contract certificates, in PEM. Required.
//   - LAB_TLS_CERT_FILE, LAB_TLS_KEY_FILE: the certificate of the log
//     server, in PEM. Required.
//
// GET /values.json returns the values of the run, for the flag --values-file of
// Octane. The program stops on SIGINT or SIGTERM.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evcorehq/octaneadapters/lab"
)

const (
	defaultAddress    = ":8110"
	defaultTLSAddress = ":8111"
	defaultHost       = "localhost:8110"
	defaultTLSHost    = "localhost:8111"
	defaultResponder  = "http://localhost:8110/ocsp"
	pathRequests      = "/ocsp/requests"
	readHeaderTimeout = 10 * time.Second
	exitFailure       = 1
	listeners         = 2
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := run(ctx, os.Getenv, logger, nil)

	stop()

	if err != nil {
		logger.Error("lab stopped", "error", err)
		os.Exit(exitFailure)
	}
}

// addresses holds the addresses that the program listens on.
type addresses struct {
	plain, secure string
}

// run serves until ctx ends. When ready is not nil, run sends the addresses on
// it once it listens.
func run(
	ctx context.Context,
	getenv func(string) string,
	logger *slog.Logger,
	ready chan<- addresses,
) error {
	mux, err := newHandler(getenv)
	if err != nil {
		return err
	}

	certificate, err := tls.LoadX509KeyPair(
		getenv("LAB_TLS_CERT_FILE"), getenv("LAB_TLS_KEY_FILE"))
	if err != nil {
		return fmt.Errorf("read the TLS certificate: %w", err)
	}

	plain, err := listen(ctx, getenv, "LAB_LISTEN_ADDRESS", defaultAddress)
	if err != nil {
		return err
	}

	secure, err := listen(
		ctx, getenv, "LAB_TLS_LISTEN_ADDRESS", defaultTLSAddress)
	if err != nil {
		return errors.Join(err, plain.Close())
	}

	server := &http.Server{ //nolint:exhaustruct_v5 // defaults are wanted
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		TLSConfig: &tls.Config{ //nolint:exhaustruct_v5 // defaults
			Certificates: []tls.Certificate{certificate},
			MinVersion:   tls.VersionTLS12,
		},
	}
	served := make(chan error, listeners)

	go func() { served <- server.Serve(plain) }()
	go func() { served <- server.ServeTLS(secure, "", "") }()

	bound := addresses{
		plain: plain.Addr().String(), secure: secure.Addr().String(),
	}
	logger.Info("serving the lab",
		"address", bound.plain, "tls_address", bound.secure)

	if ready != nil {
		ready <- bound
	}

	select {
	case err = <-served:
		return errors.Join(fmt.Errorf("serve: %w", err), server.Close())
	case <-ctx.Done():
	}

	err = server.Close()
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}

	return nil
}

// listen listens on the address of a setting.
func listen(
	ctx context.Context,
	getenv func(string) string,
	key, fallback string,
) (net.Listener, error) {
	listener, err := new(net.ListenConfig).Listen(
		ctx, "tcp", setting(getenv, key, fallback))
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	return listener, nil
}

// newHandler makes the certificates and the user of this run, and returns the
// handler of the servers.
func newHandler(getenv func(string) string) (http.Handler, error) {
	certPEM, err := os.ReadFile(getenv("LAB_V2G_CA_CERT_FILE"))
	if err != nil {
		return nil, fmt.Errorf("read the V2G root: %w", err)
	}

	keyPEM, err := os.ReadFile(getenv("LAB_V2G_CA_KEY_FILE"))
	if err != nil {
		return nil, fmt.Errorf("read the key of the V2G root: %w", err)
	}

	contracts, err := lab.NewContracts(certPEM, keyPEM,
		setting(getenv, "LAB_RESPONDER_URL", defaultResponder))
	if err != nil {
		return nil, fmt.Errorf("make the contracts: %w", err)
	}

	values, err := contracts.Values()
	if err != nil {
		return nil, fmt.Errorf("make the values: %w", err)
	}

	host := setting(getenv, "LAB_HOST", defaultHost)
	values["ocsp-requests-location"] = "http://" + host + pathRequests

	user := url.UserPassword("station", rand.Text())
	maps.Copy(values, lab.LogValues(user,
		host,
		setting(getenv, "LAB_TLS_HOST", defaultTLSHost)))

	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("encode the values: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", contracts.Provider())
	mux.Handle("POST /ocsp", contracts.Responder())
	mux.Handle("GET "+pathRequests, contracts.Requests())
	mux.Handle("/logs/", lab.NewLogServer(user))
	mux.Handle("POST "+lab.VATPath, lab.VATNumbers())
	mux.HandleFunc("GET /values.json",
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write(encoded)
		})

	return mux, nil
}

// setting returns the value of an environment variable, or fallback when it is
// empty.
func setting(getenv func(string) string, key, fallback string) string {
	value := getenv(key)
	if value == "" {
		return fallback
	}

	return value
}
