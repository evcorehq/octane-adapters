package lab

import (
	"crypto"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"golang.org/x/crypto/ocsp"
)

const (
	// maxRequestBytes bounds how much of a request the servers read.
	maxRequestBytes = 1 << 20
	// responseLifetime is how long an OCSP response is valid.
	responseLifetime = time.Hour
)

// Responder returns the OCSP responder of the certificates of the contracts
// (RFC 6960, over HTTP POST). It says that the revoked contract is revoked,
// that each other certificate of the lab is good, and that it does not know any
// other one. [Contracts.Requests] returns what it was asked.
func (c *Contracts) Responder() http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		body, err := io.ReadAll(
			http.MaxBytesReader(writer, request.Body, maxRequestBytes))
		if err != nil {
			http.Error(writer, "read the request", http.StatusBadRequest)

			return
		}

		response, err := c.respond(body)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)

			return
		}

		writer.Header().Set("Content-Type", "application/ocsp-response")
		_, _ = writer.Write(response)
	})
}

// respond returns the signed response to a request, both in DER.
func (c *Contracts) respond(body []byte) ([]byte, error) {
	request, err := ocsp.ParseRequest(body)
	if err != nil {
		return nil, fmt.Errorf("lab: read the OCSP request: %w", err)
	}

	now := time.Now()
	answer := ocsp.Response{ //nolint:exhaustruct_v5 // defaults
		Status:       ocsp.Unknown,
		SerialNumber: request.SerialNumber,
		IssuerHash:   request.HashAlgorithm,
		ThisUpdate:   now.Add(-clockSkew),
		NextUpdate:   now.Add(responseLifetime),
	}

	// The issuer of a certificate signs its status.
	issuer := c.subCA.Certificate
	signer := crypto.Signer(c.subCA.key)

	subject, known := c.lookUp(request)
	if known {
		answer.Status = ocsp.Good

		if subject.issuer == nil {
			issuer, signer = c.root, c.rootSigner
		} else {
			issuer, signer = subject.issuer.Certificate, subject.issuer.key
		}
	}

	if known && subject.Equal(c.revoked.Certificate) {
		answer.Status = ocsp.Revoked
		answer.RevokedAt = c.revoked.NotBefore
		answer.RevocationReason = ocsp.CessationOfOperation
	}

	// A requester that has only hash data takes the certificate of the signer
	// from the response.
	answer.Certificate = issuer

	response, err := ocsp.CreateResponse(issuer, issuer, answer, signer)
	if err != nil {
		return nil, fmt.Errorf("lab: sign the OCSP response: %w", err)
	}

	return response, nil
}

// OCSPRequest is what a CSMS asked the OCSP responder about: one certificate,
// with the names of OCSPRequestDataType (OCPP 2.x Part 2).
type OCSPRequest struct {
	IssuerNameHash string `json:"issuerNameHash"`
	IssuerKeyHash  string `json:"issuerKeyHash"`
	SerialNumber   string `json:"serialNumber"`
}

// Requests returns a handler that answers with the requests that the OCSP
// responder has got, the oldest first, in JSON. The certificates are new at
// each start, so a certificate that is not in the list was never checked.
func (c *Contracts) Requests() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		c.ledger.mutex.Lock()
		asked := slices.Clone(c.ledger.asked)
		c.ledger.mutex.Unlock()

		if asked == nil {
			asked = []OCSPRequest{}
		}

		writeJSON(writer, asked)
	})
}

// lookUp records the request, and returns the certificate that it asks about.
func (c *Contracts) lookUp(request *ocsp.Request) (issuedCertificate, bool) {
	c.ledger.mutex.Lock()
	defer c.ledger.mutex.Unlock()

	c.ledger.asked = append(c.ledger.asked, OCSPRequest{
		IssuerNameHash: hex.EncodeToString(request.IssuerNameHash),
		IssuerKeyHash:  hex.EncodeToString(request.IssuerKeyHash),
		SerialNumber:   request.SerialNumber.Text(hexBase),
	})

	subject, known := c.ledger.issued[request.SerialNumber.String()]

	return subject, known
}
