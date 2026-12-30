//go:build !unit && !integration

package lab_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/evcorehq/octaneadapters/lab"
	"golang.org/x/crypto/ocsp"
)

const (
	pathToken     = "/token"
	pathEnroll    = "/.well-known/cpo/simpleenroll"
	pathCACerts   = "/.well-known/cpo/cacerts"
	pathRoots     = "/v1/root/rootCerts"
	pathContracts = "/v1/ccp/signedContractData"
	stationName   = "CP01"
	namespace2    = "urn:iso:15118:2:2013:MsgDef"
	namespace20   = "urn:iso:std:iso:15118:-20:CommonMessages"
	// The start of a message of ISO 15118-2, up to the code of its kind.
	installRequest  = "\x80\x98\x02\x00\x40\x80\xc1\x01\x41\x81\xc2\x10\x50"
	updateRequest   = "\x80\x98\x02\x00\x40\x80\xc1\x01\x41\x81\xc2\x10\x70"
	request20       = "\x80\x1c\x04"
	installResponse = "\x80\x98\x02\x00\x40\x80\xc1\x01\x41\x81\xc2\x10\x60"
	updateResponse  = "\x80\x98\x02\x00\x40\x80\xc1\x01\x41\x81\xc2\x10\x80"
	response20      = "\x80\x20\x04"
)

// call sends a request to the provider, and returns the status and the body.
func call(
	t *testing.T, provider http.Handler, method, path, token, body string,
) (int, string) {
	t.Helper()

	request := httptest.NewRequestWithContext(
		t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	if path == pathToken {
		request.Header.Set(
			"Content-Type", "application/x-www-form-urlencoded")
	}

	recorder := httptest.NewRecorder()
	provider.ServeHTTP(recorder, request)

	return recorder.Code, recorder.Body.String()
}

// logIn returns a token of the provider.
func logIn(t *testing.T, provider http.Handler) string {
	t.Helper()

	status, body := call(t, provider, http.MethodPost, pathToken, "",
		"grant_type=client_credentials&client_id=a&client_secret=b")
	if status != http.StatusOK {
		t.Fatalf("token: status = %d, %s", status, body)
	}

	var answer struct {
		Token string `json:"access_token"` //nolint:tagliatelle // OAuth 2.0
	}

	err := json.Unmarshal([]byte(body), &answer)
	if err != nil || answer.Token == "" {
		t.Fatalf("token = %s, %v", body, err)
	}

	return answer.Token
}

// certificatesOnly is SignedData without signatures (RFC 5652, section 5.1).
type certificatesOnly struct {
	Version      int
	Algorithms   asn1.RawValue
	Content      asn1.RawValue
	Certificates asn1.RawValue `asn1:"tag:0"`
	SignerInfos  asn1.RawValue
}

// signedCertificates reads the certificates of a PKCS #7 message.
func signedCertificates(t *testing.T, text string) []*x509.Certificate {
	t.Helper()

	encoded, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}

	var message struct {
		Type    asn1.ObjectIdentifier
		Content certificatesOnly `asn1:"explicit,tag:0"`
	}

	rest, err := asn1.Unmarshal(encoded, &message)
	if err != nil || len(rest) > first {
		t.Fatalf("PKCS #7: %v, %d bytes left", err, len(rest))
	}

	certificates, err := x509.ParseCertificates(
		message.Content.Certificates.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	return certificates
}

// signingRequest returns a certificate signing request with a new key.
func signingRequest(t *testing.T) []byte {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	subject := pkix.Name{} //nolint:exhaustruct_v5 // defaults
	subject.CommonName = stationName
	// The domainComponent, which Go keeps only in the raw subject.
	subject.ExtraNames = []pkix.AttributeTypeAndValue{{
		//nolint:revive // the object identifier of RFC 4519, section 2.4
		Type:  asn1.ObjectIdentifier{0, 9, 2342, 19200300, 100, 1, 25},
		Value: "CPO",
	}}

	template := &x509.CertificateRequest{} //nolint:exhaustruct_v5 // defaults
	template.Subject = subject

	signing, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		t.Fatal(err)
	}

	return signing
}

// The provider signs the V2G certificate of a station (A02). Its chain ends at
// the V2G root, and the OCSP responder knows it.
func TestProviderEnrolls(t *testing.T) {
	t.Parallel()

	made := newIssued(t)
	provider := made.contracts.Provider()
	token := logIn(t, provider)

	signing := signingRequest(t)

	wanted, err := x509.ParseCertificateRequest(signing)
	if err != nil {
		t.Fatal(err)
	}

	issuer := enrolmentCA(t, provider, token, made.root)

	for name, body := range map[string]string{
		"base64": base64.StdEncoding.EncodeToString(signing),
		"PEM":    string(block("CERTIFICATE REQUEST", signing)),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			status, text := call(
				t, provider, http.MethodPost, pathEnroll, token, body)
			if status != http.StatusOK {
				t.Fatalf("status = %d, %s", status, text)
			}

			checkLeaf(
				t, made, signedCertificates(t, text)[first], issuer, wanted)
		})
	}
}

// enrolmentCA returns the CA that signs the certificates of stations. The list
// of the provider has it before the root.
func enrolmentCA(
	t *testing.T, provider http.Handler, token string, root *x509.Certificate,
) *x509.Certificate {
	t.Helper()

	_, chain := call(t, provider, http.MethodGet, pathCACerts, token, "")
	authorities := signedCertificates(t, chain)

	if len(authorities) != contracts || !authorities[second].Equal(root) {
		t.Fatalf("CAs = %d, want the sub CA and then the root",
			len(authorities))
	}

	return authorities[first]
}

// checkLeaf checks the key, the name, the issuer and the OCSP status of a
// certificate.
func checkLeaf(
	t *testing.T, made issued, leaf, issuer *x509.Certificate,
	wanted *x509.CertificateRequest,
) {
	t.Helper()

	if !bytes.Equal(
		leaf.RawSubjectPublicKeyInfo, wanted.RawSubjectPublicKeyInfo) {
		t.Error("the certificate has another key")
	}

	if !bytes.Equal(leaf.RawSubject, wanted.RawSubject) {
		t.Errorf("subject = %s, want %s", leaf.Subject, wanted.Subject)
	}

	err := leaf.CheckSignatureFrom(issuer)
	if err != nil {
		t.Error(err)
	}

	var data lab.HashData

	data.SerialNumber = leaf.SerialNumber.Text(hexBase)

	if got := askStatus(t, made, data).Status; got != ocsp.Good {
		t.Errorf("OCSP status = %d, want good", got)
	}
}

func TestProviderRoot(t *testing.T) {
	t.Parallel()

	made := newIssued(t)
	provider := made.contracts.Provider()

	_, body := call(
		t, provider, http.MethodGet, pathRoots, logIn(t, provider), "")
	want := `{"RootCertificateCollection":{"rootCertificates":[` +
		`{"caCertificate":"` +
		base64.StdEncoding.EncodeToString(made.root.Raw) + `"}]}}`

	if body != want {
		t.Errorf("roots = %s, want %s", body, want)
	}
}

// contractRequest returns the question for the request of an EV.
func contractRequest(t *testing.T, namespace, request string) string {
	t.Helper()

	body, err := json.Marshal(map[string]any{
		"certificateInstallationReq": []byte(request),
		"xsdMsgDefNamespace":         namespace,
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

// contractsAnswer is the answer of the provider with the responses for an EV.
type contractsAnswer struct {
	Response contractsResponse `json:"CCPResponse"` //nolint:tagliatelle // API
}

type contractsResponse struct {
	Content []contractContent `json:"emaidContent"`
}

type contractContent struct {
	Message contractMessage `json:"messageDef"`
}

type contractMessage struct {
	EXI []byte `json:"certificateInstallationRes"`
}

// The provider answers with the message that belongs to the request of the EV
// (M01 and M02).
func TestProviderContracts(t *testing.T) {
	t.Parallel()

	provider := newIssued(t).contracts.Provider()
	token := logIn(t, provider)

	for name, test := range map[string]struct {
		namespace, request string
		// want holds the start of each response.
		want []string
	}{
		"install": {namespace2, installRequest, []string{installResponse}},
		"update":  {namespace2, updateRequest, []string{updateResponse}},
		"short":   {namespace2, "\x80", []string{installResponse}},
		"ISO 15118-20": {
			namespace20, request20,
			[]string{response20, response20, response20},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			status, body := call(t, provider, http.MethodPost, pathContracts,
				token, contractRequest(t, test.namespace, test.request))
			if status != http.StatusOK {
				t.Fatalf("status = %d, %s", status, body)
			}

			checkContracts(t, body, test.want)
		})
	}
}

// A contract certificate pool answers with the messages alone.
func TestContractPool(t *testing.T) {
	t.Parallel()

	status, body := call(t, newIssued(t).contracts.Provider(),
		http.MethodPost, lab.PoolPath, "", poolRequest(t, installRequest))

	var answer struct {
		Status    string   `json:"status"`
		Response  []byte   `json:"exiResponse"`
		Responses [][]byte `json:"exiResponses"`
	}

	err := json.Unmarshal([]byte(body), &answer)
	if status != http.StatusOK || err != nil || answer.Status != "Accepted" ||
		!bytes.Equal(answer.Response, bytes.Join(answer.Responses, nil)) ||
		!strings.HasPrefix(
			string(bytes.Join(answer.Responses, nil)), installResponse) {
		t.Errorf("status = %d, answer = %s, %v", status, body, err)
	}
}

// EVtivity asks with paths of its own, and names no version of ISO 15118.
func TestProviderOfEVtivity(t *testing.T) {
	t.Parallel()

	provider := newIssued(t).contracts.Provider()
	token := logIn(t, provider)
	signing := signingRequest(t)
	exi := base64.StdEncoding.EncodeToString([]byte(updateRequest))

	for _, test := range []struct{ method, path, body, want string }{
		{
			http.MethodPost, "/.well-known/est/simpleenroll",
			base64.StdEncoding.EncodeToString(signing), "",
		},
		{http.MethodGet, "/.well-known/est/cacerts", "", ""},
		{
			http.MethodPost, "/ccp/getSignedContractData",
			`{"exiRequest":"` + exi + `"}`, `"exiResponse":"gJ`,
		},
	} {
		status, body := call(
			t, provider, test.method, test.path, token, test.body)
		if status != http.StatusOK || !strings.Contains(body, test.want) {
			t.Errorf("%s: status = %d, %s", test.path, status, body)
		}

		status, _ = call(t, provider, test.method, test.path, "", test.body)
		if status != http.StatusUnauthorized {
			t.Errorf("%s without a token: status = %d", test.path, status)
		}
	}
}

func TestContractPoolRefuses(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"no EXI":  poolRequest(t, "<xml>"),
		"no JSON": "[",
	} {
		status, answer := call(t, newIssued(t).contracts.Provider(),
			http.MethodPost, lab.PoolPath, "", body)
		if status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400: %s", name, status, answer)
		}
	}
}

// poolRequest returns the body of a request to a contract certificate pool.
func poolRequest(t *testing.T, exi string) string {
	t.Helper()

	body, err := json.Marshal(map[string]any{
		"iso15118SchemaVersion": namespace2, "exiRequest": []byte(exi),
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

// checkContracts checks how each response in an answer starts.
func checkContracts(t *testing.T, body string, want []string) {
	t.Helper()

	var answer contractsAnswer

	err := json.Unmarshal([]byte(body), &answer)
	if err != nil || len(answer.Response.Content) != len(want) {
		t.Fatalf("contracts = %d, %v, want %d",
			len(answer.Response.Content), err, len(want))
	}

	for index, content := range answer.Response.Content {
		got := string(content.Message.EXI)
		if !strings.HasPrefix(got, want[index]) {
			t.Errorf("response = %x, want %x first", got, want[index])
		}
	}
}

// The provider refuses what a CSMS must not send.
func TestProviderRefuses(t *testing.T) {
	t.Parallel()

	provider := newIssued(t).contracts.Provider()
	token := logIn(t, provider)

	for name, test := range map[string]struct {
		method, path, token, body string
		want                      int
	}{
		"other grant": {
			http.MethodPost, pathToken, "", "grant_type=password",
			http.StatusBadRequest,
		},
		"no token": {
			http.MethodGet, pathRoots, "", "", http.StatusUnauthorized,
		},
		"wrong token": {
			http.MethodGet, pathRoots, "other", "", http.StatusUnauthorized,
		},
		"no base64": {
			http.MethodPost, pathEnroll, token, "?", http.StatusBadRequest,
		},
		"no signing request": {
			http.MethodPost, pathEnroll, token, "AAAA", http.StatusBadRequest,
		},
		"no JSON": {
			http.MethodPost, pathContracts, token, "?", http.StatusBadRequest,
		},
		"no EXI": {
			http.MethodPost, pathContracts, token,
			contractRequest(t, namespace2, "<xml>"), http.StatusBadRequest,
		},
		"empty request": {
			http.MethodPost, pathContracts, token,
			contractRequest(t, namespace2, ""), http.StatusBadRequest,
		},
		"other namespace": {
			http.MethodPost, pathContracts, token,
			contractRequest(t, "urn:other", request20), http.StatusBadRequest,
		},
	} {
		status, body := call(
			t, provider, test.method, test.path, test.token, test.body)
		if status != test.want {
			t.Errorf("%s: status = %d, want %d: %s",
				name, status, test.want, body)
		}
	}
}

func TestProviderBrokenRequest(t *testing.T) {
	t.Parallel()

	provider := newIssued(t).contracts.Provider()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
		pathEnroll, io.NopCloser(failing{}))
	request.Header.Set("Authorization", "Bearer "+logIn(t, provider))

	recorder := httptest.NewRecorder()
	provider.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", recorder.Code)
	}
}

// The lab tells which certificates a CSMS asked the responder about.
func TestRequests(t *testing.T) {
	t.Parallel()

	made := newIssued(t)

	ask := func() string {
		recorder := httptest.NewRecorder()
		made.contracts.Requests().ServeHTTP(recorder,
			httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, "/ocsp/requests", http.NoBody))

		return strings.TrimSpace(recorder.Body.String())
	}

	if got := ask(); got != "[]" {
		t.Errorf("requests = %s, want none", got)
	}

	data := hashData(t, made.values["contract-hash-data"])[first]
	askStatus(t, made, data)

	if got := ask(); !strings.Contains(
		got, `"serialNumber":"`+data.SerialNumber+`"`) {
		t.Errorf("requests = %s, want %s", got, data.SerialNumber)
	}
}
