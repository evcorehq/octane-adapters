package evtivity

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	// signPoll is the time between two looks at the waiting requests.
	signPoll = time.Second
	// certificateLife is how long a signed certificate is valid.
	certificateLife = 90 * 24 * time.Hour
	// clockSkew is how long before now a certificate starts to be valid.
	clockSkew = time.Hour
)

var errNoRequest = errors.New("the CSR is no PEM block")

// csrRow is a row of the list of certificate requests.
type csrRow struct {
	CSR string `json:"csr"`
	ID  int    `json:"id"`
}

// SignRequests signs the certificate requests of the stations with the
// authority, until ctx ends. EVtivity signs none itself: it keeps each request
// until an operator gives the signed certificate. SignRequests gives each error
// to report and goes on.
func (t *Target) SignRequests(
	ctx context.Context,
	authority *tls.Certificate,
	report func(error),
) {
	for ctx.Err() == nil {
		err := t.signWaiting(ctx, authority)
		if err != nil && ctx.Err() == nil {
			report(err)
		}

		pause(ctx, signPoll)
	}
}

// signWaiting signs each request that waits. One that it can't sign does not
// stop the others.
func (t *Target) signWaiting(
	ctx context.Context,
	authority *tls.Certificate,
) error {
	const list = "/v1/pnc/csr-requests"

	var answer struct {
		Data []csrRow `json:"data"`
	}

	query := url.Values{"status": {"pending"}, "limit": {pageSize}}

	_, err := t.call(
		ctx, http.MethodGet, list+"?"+query.Encode(), nil, &answer)
	if err != nil {
		return fmt.Errorf("list the certificate requests: %w", err)
	}

	var failed []error

	for _, row := range answer.Data {
		signed, err := sign(row.CSR, authority)
		if err != nil {
			failed = append(failed, fmt.Errorf("%w: sign request %d: %w",
				control.ErrCSMSRefused, row.ID, err))

			continue
		}

		_, err = t.call(ctx, http.MethodPost,
			list+"/"+strconv.Itoa(row.ID)+"/sign",
			map[string]string{"signedCertificateChain": signed}, nil)
		if err != nil {
			failed = append(failed, fmt.Errorf(
				"give the certificate of request %d: %w", row.ID, err))
		}
	}

	return errors.Join(failed...)
}

// sign returns the certificate for a request, in PEM.
func sign(request string, authority *tls.Certificate) (string, error) {
	block, _ := pem.Decode([]byte(request))
	if block == nil {
		return "", errNoRequest
	}

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("read the CSR: %w", err)
	}

	now := time.Now()

	//nolint:exhaustruct_v5 // the other fields stay absent
	template := &x509.Certificate{
		Subject:     csr.Subject,
		NotBefore:   now.Add(-clockSkew),
		NotAfter:    now.Add(certificateLife),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},

		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, authority.Leaf, csr.PublicKey,
		authority.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("make the certificate: %w", err)
	}

	//nolint:exhaustruct_v5 // a certificate has no headers
	return string(pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: der,
	})), nil
}
