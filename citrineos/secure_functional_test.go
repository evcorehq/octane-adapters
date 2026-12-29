//go:build !unit && !integration

package citrineos_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/octaneadapters/citrineos"
	"github.com/evcorehq/octaneadapters/control"
)

const (
	acceptLimit = 5 * time.Second
	acceptPoll  = 10 * time.Millisecond

	never = 0
	once  = 1
	twice = 2
	first = 0

	successObject = `{"success":true}`
)

// accept makes a station accept a configuration value.
func (f *fakeCitrine) accept(value string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.accepted[value] = firstRowID
}

// matching returns the exchanges whose request has the text.
func (f *fakeCitrine) matching(text string) []exchange {
	f.mu.Lock()
	defer f.mu.Unlock()

	var found []exchange

	for _, sent := range f.exchanges {
		if strings.Contains(sent.line+string(sent.raw), text) {
			found = append(found, sent)
		}
	}

	return found
}

// register registers the station and fails the test when that fails.
func register(
	t *testing.T, target *citrineos.Target, station control.Station,
) {
	t.Helper()

	err := target.RegisterStation(t.Context(), stationID, station)
	if err != nil {
		t.Fatal(err)
	}
}

// CitrineOS refuses the status of a connector that it does not know on its
// ports for the security profiles.
func TestRegisterStationConnector(t *testing.T) {
	t.Parallel()

	fake := newFake()
	fake.restBody = successObject
	target := newTarget(t, fake)
	password := hex.EncodeToString([]byte(passwordText))

	register(t, target, noPassword())

	if got := fake.matching("Evses"); len(got) != never {
		t.Errorf("a station without security got an EVSE: %v", got)
	}

	register(t, target, registration(profileBasicAuth, &password))
	register(t, target, registration(profileBasicAuth, &password))

	inserts := fake.matching("insert_Evses_one")
	if len(inserts) != once {
		t.Fatalf("%d EVSEs, want 1", len(inserts))
	}

	const want = `{"Connectors":{"data":[{"connectorId":1,` +
		`"createdAt":"2026-12-20T17:00:00Z","evseTypeConnectorId":1,` +
		`"stationId":1,"tenantId":1,"updatedAt":"2026-12-20T17:00:00Z"}]},` +
		`"createdAt":"2026-12-20T17:00:00Z","evseTypeId":1,"stationId":1,` +
		`"tenantId":1,"updatedAt":"2026-12-20T17:00:00Z"}`

	got, err := json.Marshal(inserts[first].object())
	if err != nil || string(got) != want {
		t.Errorf("EVSE %s, %v; want %s", got, err, want)
	}
}

// The adapter reports an EVSE that CitrineOS refuses.
func TestRegisterStationConnectorRefused(t *testing.T) {
	t.Parallel()

	password := hex.EncodeToString([]byte(passwordText))

	for _, refused := range []string{"rows: Evses", "insert_Evses_one"} {
		fake := newFake()
		fake.graphQL = func(req graphQLRequest) string {
			if strings.Contains(req.Query, refused) {
				return `{"errors":[{"message":"no"}]}`
			}

			return fake.defaultGraphQL(req)
		}

		err := newTarget(t, fake).RegisterStation(t.Context(), stationID,
			registration(profileBasicAuth, &password))
		if !errors.Is(err, control.ErrCSMSRefused) {
			t.Errorf(refusedFmt, refused, err)
		}
	}
}

// waitFor returns the exchanges whose request has the text, as soon as there
// are count of them.
func (f *fakeCitrine) waitFor(text string, count int) []exchange {
	for end := time.Now().Add(acceptLimit); time.Now().Before(end); {
		found := f.matching(text)
		if len(found) >= count {
			return found
		}

		time.Sleep(acceptPoll)
	}

	return nil
}

// CitrineOS keeps the old password until an operator sets the one that the
// station accepted. The adapter tries again when CitrineOS fails to store it.
func TestSendCommandNewPassword(t *testing.T) {
	t.Parallel()

	const command = "/commands/setStationPassword"

	fake := newFake()
	fake.restBody = successBody
	fake.failures = once
	target := newTarget(t, fake)
	password := hex.EncodeToString([]byte(passwordText))

	for _, payload := range []string{
		`{"key":"HeartbeatInterval","value":"60"}`,
		`{"key":"AuthorizationKey","value":"` + password + `"}`,
	} {
		err := target.SendCommand(t.Context(), stationID,
			"ChangeConfiguration", json.RawMessage(payload))
		if err != nil {
			t.Fatal(err)
		}
	}

	if got := fake.matching(command); len(got) != never {
		t.Fatal("the adapter set the password before the station accepted it")
	}

	fake.accept(password)

	sent := fake.waitFor(command, twice)
	if len(sent) != twice || sent[once].body["password"] != passwordText {
		t.Errorf("password requests = %v, want two with %s", sent, passwordText)
	}

	if got := fake.matching(`"60"`); len(got) != once {
		t.Errorf("requests about another key = %v, want one", got)
	}
}
