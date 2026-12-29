package csms

import (
	"fmt"
	"io"
	"net/http"

	"github.com/evcorehq/octaneadapters/control"
)

// maxAnswerBytes bounds how much of an answer [Exchange] reads.
const maxAnswerBytes = 1 << 22

// Answer is an HTTP answer of a CSMS, read to its end.
type Answer struct {
	Header http.Header
	Body   []byte
	Status int
}

// Exchange sends the request, and returns the answer with any status. Without a
// whole answer, the error is [control.ErrCSMSUnavailable].
func Exchange(client *http.Client, req *http.Request) (Answer, error) {
	resp, err := client.Do(req) //nolint:gosec // the settings name the CSMS
	if err != nil {
		return Answer{}, fmt.Errorf("%w: %w", control.ErrCSMSUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the answer is read by then

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes))
	if err != nil {
		return Answer{}, fmt.Errorf("%w: read the answer: %w",
			control.ErrCSMSUnavailable, err)
	}

	return Answer{
		Header: resp.Header, Body: body, Status: resp.StatusCode,
	}, nil
}
