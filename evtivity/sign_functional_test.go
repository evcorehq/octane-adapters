//go:build !unit && !integration

package evtivity_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/control"
)

const (
	listRequests = "GET /v1/pnc/csr-requests"
	giveSigned   = "POST /v1/pnc/csr-requests/7/sign"
	waitingID    = 7
)

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// testCA returns a CA that is valid for an hour.
func testCA(t *testing.T) *tls.Certificate {
	t.Helper()

	key := newKey(t)

	//nolint:exhaustruct_v5 // the other fields stay absent
	template := &x509.Certificate{
		SerialNumber: big.NewInt(evse),
		Subject:      pkix.Name{CommonName: "CA"},
		NotAfter:     time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // the other fields stay absent
	return &tls.Certificate{
		Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf,
	}
}

// waiting is the list with these certificate requests. The last one has the
// number waitingID.
func waiting(t *testing.T, requests ...string) answer {
	t.Helper()

	rows := make([]map[string]any, len(requests))
	id := waitingID

	for index, request := range slices.Backward(requests) {
		rows[index] = map[string]any{"id": id, "csr": request}
		id++
	}

	body, err := json.Marshal(map[string]any{"data": rows})
	if err != nil {
		t.Fatal(err)
	}

	return ok(string(body))
}

func newRequest(t *testing.T) string {
	t.Helper()

	//nolint:exhaustruct_v5 // the other fields stay absent
	der, err := x509.CreateCertificateRequest(rand.Reader,
		&x509.CertificateRequest{
			Subject: pkix.Name{CommonName: stationID},
		}, newKey(t))
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // a request has no headers
	return string(pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE REQUEST", Bytes: der,
	}))
}

// EVtivity keeps a request until the operator gives the certificate.
func TestSignRequests(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listRequests: waiting(t, newRequest(t)), giveSigned: ok(stored),
	})
	authority := testCA(t)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	target.SignRequests(ctx, authority, func(err error) { t.Error(err) })

	var given struct {
		Chain string `json:"signedCertificateChain"`
	}

	err := json.Unmarshal([]byte(csms.bodies[giveSigned]), &given)
	if err != nil {
		t.Fatal(err)
	}

	block, _ := pem.Decode([]byte(given.Chain))
	if block == nil {
		t.Fatalf("chain = %q, want a certificate", given.Chain)
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	if leaf.Subject.CommonName != stationID ||
		leaf.CheckSignatureFrom(authority.Leaf) != nil {
		t.Errorf("certificate of %s, want one of CP01 that the CA signed",
			leaf.Subject)
	}
}

// A request that is not valid does not stop the ones after it.
func TestSignRequestsGoesOn(t *testing.T) {
	t.Parallel()

	target, csms := newTarget(t, map[string]answer{
		listRequests: waiting(t, "text", newRequest(t)),
		giveSigned:   ok(stored),
	})
	ctx, cancel := context.WithCancel(t.Context())

	target.SignRequests(ctx, testCA(t), func(error) { cancel() })

	if csms.bodies[giveSigned] == "" {
		t.Error("the second request got no certificate")
	}
}

func TestSignRequestsRefused(t *testing.T) {
	t.Parallel()

	const noRequest = "-----BEGIN X-----\nAA==\n-----END X-----\n"

	for name, answers := range map[string]map[string]answer{
		"list":    {},
		"no PEM":  {listRequests: waiting(t, "text")},
		"no CSR":  {listRequests: waiting(t, noRequest)},
		"refused": {listRequests: waiting(t, newRequest(t))},
	} {
		target, _ := newTarget(t, answers)
		ctx, cancel := context.WithCancel(t.Context())

		var got error

		target.SignRequests(ctx, testCA(t), func(err error) {
			got = err

			cancel()
		})

		if !errors.Is(got, control.ErrCSMSRefused) {
			t.Errorf("%s: error = %v, want ErrCSMSRefused", name, got)
		}
	}
}
