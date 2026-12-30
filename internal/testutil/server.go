package testutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
)

// serverAddress is an address for documentation (RFC 5737), so nothing listens
// there.
const serverAddress = "192.0.2.1:80"

var errNoServer = errors.New("testutil: no server at this address")

// NewServer starts a server for the handler that has its connections in memory.
// It stops at the end of the test. Only the client of the server, from its
// method Client, reaches it, and that client reaches no other address.
//
// A fuzz test starts a server for each input. With a real connection for each
// one, the system has no free port after some seconds.
func NewServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	listener := &memoryListener{
		conns: make(chan net.Conn), closed: make(chan struct{}),
		once: sync.Once{},
	}

	server := httptest.NewUnstartedServer(handler)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	server.Client().Transport = &http.Transport{ //nolint:exhaustruct_v5
		DialContext: listener.dial,
	}
	t.Cleanup(server.Client().CloseIdleConnections)

	return server
}

// memoryListener gives the server one end of a pipe for each connection.
type memoryListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *memoryListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memoryListener) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

func (*memoryListener) Addr() net.Addr {
	return net.TCPAddrFromAddrPort(netip.MustParseAddrPort(serverAddress))
}

func (l *memoryListener) dial(
	ctx context.Context, _, address string,
) (net.Conn, error) {
	if address != serverAddress {
		return nil, fmt.Errorf("%w: %s", errNoServer, address)
	}

	client, server := net.Pipe()

	select {
	case l.conns <- server:
		return client, nil
	case <-l.closed:
		return nil, net.ErrClosed
	case <-ctx.Done():
		return nil, fmt.Errorf("testutil: dial: %w", ctx.Err())
	}
}
