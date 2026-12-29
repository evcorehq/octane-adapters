//go:build !unit && !integration

package citrineos_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const (
	pathToken   = "/dev/token"
	pathGraphQL = "/graphql"
	varIDToken  = "idToken"
	emptyRows   = `{"data":{"rows":[]}}`
	insertedRow = `{"data":{"row":{"id":1}}}`
	firstRowID  = 1
	notSet      = 0
	evseKey     = "evse"
)

// object is the "object" variable of a GraphQL insert.
type object struct {
	OcppConnectionName string `json:"ocppConnectionName"`
	IDToken            string `json:"idToken"`
}

// variables are the GraphQL variables the fake reads.
type variables struct {
	Name    string `json:"name"`
	IDToken string `json:"idToken"`
	Value   string `json:"value"`
	Object  object `json:"object"`
}

// graphQLRequest is the body of a GraphQL request.
type graphQLRequest struct {
	Query     string    `json:"query"`
	Variables variables `json:"variables"`
}

// objectVariables are the GraphQL variables with "object" as a map.
type objectVariables struct {
	Object map[string]any `json:"object"`
}

// objectRequest reads the "object" variable as a map, for checks.
type objectRequest struct {
	Variables objectVariables `json:"variables"`
}

// exchange is one request that the fake received.
type exchange struct {
	header http.Header
	body   map[string]any
	line   string
	raw    []byte
}

// refusal is the answer to the requests of one path.
type refusal struct {
	path   string
	status int
	body   string
}

// fakeCitrine stands in for the CitrineOS REST and GraphQL APIs.
type fakeCitrine struct {
	graphQL  func(req graphQLRequest) string
	stations map[string]int
	auths    map[string]int
	evses    map[string]int
	// accepted holds the values that a station accepted.
	accepted map[string]int
	restBody string
	// refused is a request that gets an answer of its own.
	refused refusal
	// failures is the number of new passwords that the CSMS fails to store.
	failures   int
	exchanges  []exchange
	tokens     int
	restStatus int
	gqlStatus  int
	mu         sync.Mutex
	reject     bool
}

func newFake() *fakeCitrine {
	fake := &fakeCitrine{
		graphQL:    nil,
		stations:   map[string]int{},
		auths:      map[string]int{},
		evses:      map[string]int{},
		accepted:   map[string]int{},
		restBody:   "",
		refused:    refusal{path: "", status: notSet, body: ""},
		failures:   never,
		exchanges:  nil,
		tokens:     notSet,
		restStatus: notSet,
		gqlStatus:  notSet,
		mu:         sync.Mutex{},
		reject:     false,
	}
	fake.graphQL = fake.defaultGraphQL

	return fake
}

func (f *fakeCitrine) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	raw, _ := io.ReadAll(req.Body)

	var body map[string]any

	_ = json.Unmarshal(raw, &body)
	f.exchanges = append(f.exchanges, exchange{
		header: req.Header.Clone(),
		body:   body,
		line:   req.Method + " " + req.URL.Path + "?" + req.URL.RawQuery,
		raw:    raw,
	})

	switch req.URL.Path {
	case pathToken:
		f.tokens++
		_, _ = io.WriteString(writer,
			`{"accessToken":"tok`+strconv.Itoa(f.tokens)+`"}`)
	case pathGraphQL:
		f.serveGraphQL(writer, raw)
	default:
		if f.refused.path != "" &&
			strings.HasSuffix(req.URL.Path, f.refused.path) {
			writer.WriteHeader(f.refused.status)
			_, _ = io.WriteString(writer, f.refused.body)

			return
		}

		if f.restBody == successBody && f.serveOne(writer, req.URL.Path) {
			return
		}

		f.serveREST(writer)
	}
}

// serveOne answers a request that gets one confirmation, not a list. It reports
// whether path is such a request.
func (f *fakeCitrine) serveOne(writer http.ResponseWriter, path string) bool {
	switch {
	case strings.HasSuffix(path, "/setStationPassword") && f.failures > never:
		f.failures--

		_, _ = io.WriteString(writer, `{"success":false}`)
	case strings.HasSuffix(path, "/setStationPassword"),
		strings.HasSuffix(path, "/provisionStationVariables"):
		_, _ = io.WriteString(writer, `{"success":true}`)
	default:
		return false
	}

	return true
}

func (f *fakeCitrine) serveGraphQL(writer http.ResponseWriter, raw []byte) {
	if f.gqlStatus != notSet {
		writer.WriteHeader(f.gqlStatus)

		return
	}

	var req graphQLRequest

	_ = json.Unmarshal(raw, &req)
	_, _ = io.WriteString(writer, f.graphQL(req))
}

func (f *fakeCitrine) serveREST(writer http.ResponseWriter) {
	if f.reject {
		f.reject = false

		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	if f.restStatus != notSet {
		writer.WriteHeader(f.restStatus)
	}

	_, _ = io.WriteString(writer, f.restBody)
}

func (f *fakeCitrine) defaultGraphQL(req graphQLRequest) string {
	vars := req.Variables

	switch {
	case strings.Contains(req.Query, "rows: ChargingStations"):
		return rowsAnswer(f.stations, vars.Name)
	case strings.Contains(req.Query, "rows: Authorizations"):
		return rowsAnswer(f.auths, vars.IDToken)
	case strings.Contains(req.Query, "insert_ChargingStations_one"):
		f.stations[vars.Object.OcppConnectionName] = len(f.stations) +
			firstRowID
	case strings.Contains(req.Query, "insert_Authorizations_one"):
		f.auths[vars.Object.IDToken] = len(f.auths) + firstRowID
	case strings.Contains(req.Query, "rows: Evses"):
		return rowsAnswer(f.evses, evseKey)
	case strings.Contains(req.Query, "insert_Evses_one"):
		f.evses[evseKey] = firstRowID
	case strings.Contains(req.Query, "rows: ChangeConfigurations"):
		return rowsAnswer(f.accepted, vars.Value)
	default:
	}

	return insertedRow
}

func rowsAnswer(table map[string]int, key string) string {
	rowID, ok := table[key]
	if !ok {
		return emptyRows
	}

	return `{"data":{"rows":[{"id":` + strconv.Itoa(rowID) + `}]}}`
}

// last returns the last exchange.
func (f *fakeCitrine) last() exchange {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.exchanges[len(f.exchanges)-firstRowID]
}

// object returns the "object" GraphQL variable of an exchange.
func (e exchange) object() map[string]any {
	var req objectRequest

	_ = json.Unmarshal(e.raw, &req)

	return req.Variables.Object
}

// query returns the GraphQL query of an exchange.
func (e exchange) query() string {
	var req graphQLRequest

	_ = json.Unmarshal(e.raw, &req)

	return req.Query
}
