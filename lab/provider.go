package lab

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/x509"
	"embed"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The namespaces of the ISO 15118 messages about contract certificates: the
// values of iso15118SchemaVersion (OCPP 2.x Part 2, Get15118EVCertificate).
const (
	namespace2  = "urn:iso:15118:2:2013:MsgDef"
	namespace20 = "urn:iso:std:iso:15118:-20:CommonMessages"
)

const (
	bearer        = "Bearer "
	grantType     = "client_credentials"
	tokenLifetime = 3600
	headerType    = "Content-Type"
	typeJSON      = "application/json"
	typePKCS7     = "application/pkcs7-mime"
	// exiHeader is the first byte of an EXI message without options: version 1,
	// and no options in the message (EXI 1.0, section 5).
	exiHeader = 0x80
	// updateOffset is where a request of ISO 15118-2 names its message, and
	// updateCode is a CertificateUpdateReq there. This holds for a header with
	// a SessionID of 8 bytes and without a signature.
	updateOffset = 12
	updateCode   = 0x7
	codeShift    = 4
)

// The errors of a request that the provider refuses.
var (
	errNotEXI    = errors.New("lab: the request of the EV is no EXI message")
	errNamespace = errors.New("lab: unknown xsdMsgDefNamespace")
)

//go:embed exi/*.exi
var recorded embed.FS

// Provider returns the contract certificate provider: the HTTP API of the
// Hubject Plug&Charge ecosystem, as far as a CSMS needs it for the stories.
//
//   - POST /token gives an OAuth 2.0 token to every client. The other requests
//     need it.
//   - POST /.well-known/cpo/simpleenroll signs a request for a V2G certificate
//     of a station (RFC 7030, use case A02).
//   - GET /.well-known/cpo/cacerts returns the CAs of that certificate: the sub
//     CA, then the V2G root.
//   - GET /v1/root/rootCerts returns the V2G root.
//   - POST /v1/ccp/signedContractData answers the request of an EV for its
//     contract certificates (use cases M01 and M02): one for ISO 15118-2, three
//     for ISO 15118-20. The answers are recorded messages, so an EV cannot use
//     them.
//
// EVtivity asks for the certificates below /.well-known/est, and sends the
// request of a [PoolPath] to POST /ccp/getSignedContractData.
func (c *Contracts) Provider() http.Handler {
	token := rand.Text()
	closed := http.NewServeMux()

	for _, label := range []string{"cpo", "est"} {
		closed.HandleFunc(
			"POST /.well-known/"+label+"/simpleenroll", c.enroll)
		closed.HandleFunc("GET /.well-known/"+label+"/cacerts",
			func(writer http.ResponseWriter, _ *http.Request) {
				writeCertificates(writer, c.cpoSubCA.Certificate, c.root)
			})
	}

	closed.HandleFunc("GET /v1/root/rootCerts", c.rootCertificates)
	closed.HandleFunc("POST /v1/ccp/signedContractData", signedContractData)
	closed.HandleFunc("POST /ccp/getSignedContractData", contractPool)

	open := http.NewServeMux()
	open.HandleFunc("POST "+PoolPath, contractPool)
	open.HandleFunc("POST /token",
		func(writer http.ResponseWriter, request *http.Request) {
			giveToken(writer, request, token)
		})
	open.HandleFunc("/",
		func(writer http.ResponseWriter, request *http.Request) {
			if request.Header.Get("Authorization") != bearer+token {
				http.Error(writer, "wrong token", http.StatusUnauthorized)

				return
			}

			closed.ServeHTTP(writer, request)
		})

	return open
}

// giveToken answers a client credentials request (RFC 6749, section 4.4).
func giveToken(
	writer http.ResponseWriter, request *http.Request, token string,
) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBytes)

	if request.PostFormValue("grant_type") != grantType {
		http.Error(writer, "want grant_type "+grantType, http.StatusBadRequest)

		return
	}

	writeJSON(writer, map[string]any{
		"access_token": token, "token_type": "Bearer",
		"expires_in": tokenLifetime,
	})
}

// enroll signs a certificate signing request: PKCS #10 in base64, or in PEM.
func (c *Contracts) enroll(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(
		http.MaxBytesReader(writer, request.Body, maxRequestBytes))
	if err != nil {
		http.Error(writer, errBody, http.StatusBadRequest)

		return
	}

	signed, err := c.signRequest(body)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)

		return
	}

	writeCertificates(writer, signed)
}

// signRequest returns the V2G certificate for a certificate signing request.
func (c *Contracts) signRequest(body []byte) (*x509.Certificate, error) {
	encoded, err := decodeRequest(body)
	if err != nil {
		return nil, err
	}

	signing, err := x509.ParseCertificateRequest(encoded)
	if err != nil {
		return nil, fmt.Errorf("lab: read the signing request: %w", err)
	}

	err = signing.CheckSignature()
	if err != nil {
		return nil, fmt.Errorf("lab: check the signing request: %w", err)
	}

	signed, err := c.sign(
		signing.Subject, signing.PublicKey, lowSerial, &c.cpoSubCA)
	if err != nil {
		return nil, err
	}

	c.know(signed, &c.cpoSubCA)

	return signed, nil
}

// decodeRequest returns the DER form of a request in PEM or in base64.
func decodeRequest(body []byte) ([]byte, error) {
	block, _ := pem.Decode(body)
	if block != nil {
		return block.Bytes, nil
	}

	encoded, err := base64.StdEncoding.DecodeString(
		strings.Join(strings.Fields(string(body)), ""))
	if err != nil {
		return nil, fmt.Errorf("lab: read the signing request: %w", err)
	}

	return encoded, nil
}

// rootCertificates returns the V2G root.
func (c *Contracts) rootCertificates(
	writer http.ResponseWriter, _ *http.Request,
) {
	type root struct {
		CACertificate []byte `json:"caCertificate"`
	}

	writeJSON(writer, map[string]any{
		"RootCertificateCollection": map[string]any{
			"rootCertificates": []root{{CACertificate: c.root.Raw}},
		},
	})
}

// errBody is the answer to a body that is not the JSON of the request.
const errBody = "read the request"

// PoolPath is the path of a contract certificate pool, as Codetics OCPP asks
// one. EV Supervision Lite sends the same request, and reads one response.
const PoolPath = "/pool"

// contractPool answers the request of an EV with recorded messages, one for
// each contract. A request without a schema is one of ISO 15118-2.
func contractPool(writer http.ResponseWriter, request *http.Request) {
	var question struct {
		Request []byte `json:"exiRequest"`
		Schema  string `json:"iso15118SchemaVersion"`
	}

	err := json.NewDecoder(
		http.MaxBytesReader(writer, request.Body, maxRequestBytes),
	).Decode(&question)
	if err != nil {
		http.Error(writer, errBody, http.StatusBadRequest)

		return
	}

	recordings, ok := recordedAnswers(
		writer, cmp.Or(question.Schema, namespace2), question.Request)
	if ok {
		writeJSON(writer, map[string]any{
			"status": "Accepted", "exiResponse": recordings[first],
			"exiResponses": recordings,
		})
	}
}

// recordedAnswers returns the recorded messages for the request of an EV. It
// answers a wrong request itself, and then reports false.
func recordedAnswers(
	writer http.ResponseWriter,
	namespace string,
	request []byte,
) ([][]byte, bool) {
	names, err := responses(namespace, request)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)

		return nil, false
	}

	recordings := make([][]byte, len(names))

	for index, name := range names {
		// The files are part of the program, so reading them never fails.
		recordings[index], _ = recorded.ReadFile("exi/" + name + ".exi")
	}

	return recordings, true
}

// signedContractData answers the request of an EV with recorded messages.
func signedContractData(writer http.ResponseWriter, request *http.Request) {
	var question struct {
		Request   []byte `json:"certificateInstallationReq"`
		Namespace string `json:"xsdMsgDefNamespace"`
	}

	err := json.NewDecoder(
		http.MaxBytesReader(writer, request.Body, maxRequestBytes),
	).Decode(&question)
	if err != nil {
		http.Error(writer, errBody, http.StatusBadRequest)

		return
	}

	recordings, ok := recordedAnswers(
		writer, question.Namespace, question.Request)
	if !ok {
		return
	}

	type message struct {
		Response []byte `json:"certificateInstallationRes"`
	}

	type content struct {
		Message message `json:"messageDef"`
	}

	contents := make([]content, len(recordings))

	for index, recording := range recordings {
		contents[index].Message.Response = recording
	}

	writeJSON(writer, map[string]any{
		"CCPResponse": map[string]any{"emaidContent": contents},
	})
}

// responses returns the names of the recorded responses to the request of an
// EV.
func responses(namespace string, request []byte) ([]string, error) {
	if !bytes.HasPrefix(request, []byte{exiHeader}) {
		return nil, errNotEXI
	}

	switch namespace {
	case namespace2:
		if len(request) > updateOffset &&
			request[updateOffset]>>codeShift == updateCode {
			return []string{"update-response-2"}, nil
		}

		return []string{"installation-response-2"}, nil
	case namespace20:
		return []string{
			"installation-response-20-1", "installation-response-20-2",
			"installation-response-20-3",
		}, nil
	default:
		return nil, fmt.Errorf("%w: %q", errNamespace, namespace)
	}
}

func writeJSON(writer http.ResponseWriter, value any) {
	writer.Header().Set(headerType, typeJSON)

	encoded, err := json.Marshal(value)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)

		return
	}

	_, _ = writer.Write(encoded)
}

// writeCertificates answers with certificates in a PKCS #7 message without
// signatures, in base64: the "certs-only" message of RFC 7030, section 4.1.3.
func writeCertificates(
	writer http.ResponseWriter, certificates ...*x509.Certificate,
) {
	encoded, err := certsOnly(certificates)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)

		return
	}

	writer.Header().Set(headerType, typePKCS7)
	writer.Header().Set("Content-Transfer-Encoding", "base64")
	_, _ = io.WriteString(writer, base64.StdEncoding.EncodeToString(encoded))
}

// The content types of PKCS #7 in DER: 1.2.840.113549.1.7.1 is data, and
// 1.2.840.113549.1.7.2 is signed data.
const (
	oidData       = "\x2a\x86\x48\x86\xf7\x0d\x01\x07\x01"
	oidSignedData = "\x2a\x86\x48\x86\xf7\x0d\x01\x07\x02"
)

// contentInfo is ContentInfo without a content (RFC 5652, section 3).
type contentInfo struct {
	Type asn1.RawValue
}

// certificatesOnly is SignedData without signatures (RFC 5652, section 5.1).
type certificatesOnly struct {
	Version      int
	Algorithms   asn1.RawValue
	Content      contentInfo
	Certificates asn1.RawValue
	SignerInfos  asn1.RawValue
}

// certsOnly returns SignedData with certificates and nothing else. The
// certificates keep their order.
func certsOnly(certificates []*x509.Certificate) ([]byte, error) {
	var chain []byte
	for _, certificate := range certificates {
		chain = append(chain, certificate.Raw...)
	}

	empty := asn1.RawValue{ //nolint:exhaustruct_v5 // an empty set
		Tag: asn1.TagSet, IsCompound: true,
	}

	encoded, err := asn1.Marshal(struct {
		Type    asn1.RawValue
		Content certificatesOnly `asn1:"explicit,tag:0"`
	}{
		Type: identifier(oidSignedData),
		Content: certificatesOnly{
			Version: one, Algorithms: empty,
			Content: contentInfo{Type: identifier(oidData)},
			Certificates: asn1.RawValue{ //nolint:exhaustruct_v5 // implicit
				Class: asn1.ClassContextSpecific, IsCompound: true,
				Bytes: chain,
			},
			SignerInfos: empty,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("lab: encode the certificates: %w", err)
	}

	return encoded, nil
}

// identifier returns an object identifier from its content in DER.
func identifier(content string) asn1.RawValue {
	return asn1.RawValue{ //nolint:exhaustruct_v5 // a primitive value
		Tag: asn1.TagOID, Bytes: []byte(content),
	}
}
