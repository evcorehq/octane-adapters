package testutil

import (
	"net/http"
	"net/http/httptest"
)

// CSMSURL is a base address for a client of Client. Nothing listens there.
const CSMSURL = "https://csms.invalid"

const noTimeout = 0

// Client returns a client that gives each request to handler in memory. It
// opens no connection. A fuzz target makes thousands of requests in a second,
// and with real ones the system has no free port left.
func Client(handler http.Handler) *http.Client {
	return &http.Client{
		Transport: memory{handler: handler}, CheckRedirect: nil, Jar: nil,
		Timeout: noTimeout,
	}
}

type memory struct{ handler http.Handler }

// RoundTrip gives the handler its own copy of the request, with a body that is
// never nil, as a server does.
func (m memory) RoundTrip(req *http.Request) (*http.Response, error) {
	err := req.Context().Err()
	if err != nil {
		return nil, err //nolint:wrapcheck // the client adds the request
	}

	received := req.Clone(req.Context())
	if received.Body == nil {
		received.Body = http.NoBody
	}

	recorder := httptest.NewRecorder()
	m.handler.ServeHTTP(recorder, received)

	_ = received.Body.Close()

	resp := recorder.Result()
	resp.Request = req

	return resp, nil
}
