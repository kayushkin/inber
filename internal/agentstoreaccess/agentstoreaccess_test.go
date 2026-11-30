package agentstoreaccess

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/kayushkin/agent-store"
	"github.com/kayushkin/inber/internal/llmbridgeclient"
)

// fakeBridge answers the agent-store routes the way llm-bridge-server's
// internal/agents handlers do, from fixed rows.
type fakeBridge struct {
	posted []agentstore.AgentHarness
	tokens []string
}

func (f *fakeBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.tokens = append(f.tokens, r.Header.Get("Authorization"))
	task := "writing tests"
	since := int64(1700000000)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/agents":
		json.NewEncoder(w).Encode([]map[string]any{
			{"id": 1, "slug": "claxon", "display_name": "Claxon", "emoji": "🦀", "status": "working", "status_task": task, "status_since": since},
			{"id": 2, "slug": "quiet", "display_name": "Quiet", "status": "idle"},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/configs" && r.URL.Query().Get("harness") == "inber":
		json.NewEncoder(w).Encode(map[string]any{
			"default": "claxon",
			"agents":  []map[string]any{{"slug": "claxon", "name": "Claxon", "model": "claude-opus-5-5", "tools": []string{"shell"}}},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/agents/claxon/harnesses":
		json.NewEncoder(w).Encode([]agentstore.AgentHarness{{AgentID: 1, HarnessID: "inber", ModelPrimary: "claude-opus-5-5", MaxTurns: 9}})
	case r.Method == http.MethodPost && r.URL.Path == "/agents/claxon/harnesses":
		// The bridge refuses a field it does not know.
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var harness agentstore.AgentHarness
		if err := decoder.Decode(&harness); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.posted = append(f.posted, harness)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(harness)
	case strings.HasPrefix(r.URL.Path, "/agents/"):
		http.Error(w, `{"error":"agent not found"}`, http.StatusNotFound)
	default:
		http.Error(w, "unexpected "+r.Method+" "+r.URL.String(), http.StatusTeapot)
	}
}

func openThroughFakeBridge(t *testing.T) (Store, *fakeBridge) {
	t.Helper()
	fake := &fakeBridge{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := llmbridgeclient.New(server.URL, "service-principal-token")
	if err != nil {
		t.Fatal(err)
	}
	store, err := Location{Bridge: client}.Open()
	if err != nil {
		t.Fatal(err)
	}
	return store, fake
}

func TestTheBridgeGivesTheInberAgentConfigsAndTheDefault(t *testing.T) {
	store, fake := openThroughFakeBridge(t)
	configs, defaultSlug, err := store.AllAgentConfigs("inber")
	if err != nil {
		t.Fatal(err)
	}
	if defaultSlug != "claxon" || len(configs) != 1 || configs[0].Slug != "claxon" || configs[0].DisplayName != "Claxon" || configs[0].Model != "claude-opus-5-5" {
		t.Errorf("default %q, configs %+v", defaultSlug, configs)
	}
	for _, token := range fake.tokens {
		if token != "Bearer service-principal-token" {
			t.Errorf("a call carried Authorization %q", token)
		}
	}
}

func TestTheBridgeStatusesLeaveOutAgentsWithNothingRecorded(t *testing.T) {
	store, _ := openThroughFakeBridge(t)
	statuses, err := store.ListStatuses()
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 1 || statuses[0].AgentSlug != "claxon" || statuses[0].Status != "working" || *statuses[0].Task != "writing tests" || *statuses[0].StartedAt != 1700000000 {
		t.Fatalf("statuses = %+v", statuses)
	}

	quiet, err := store.GetStatus("quiet")
	if err != nil || len(quiet) != 0 {
		t.Errorf("a known agent with nothing recorded: %+v, %v", quiet, err)
	}
	if _, err := store.GetStatus("no-such-agent"); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("an unknown agent: %v", err)
	}
}

func TestTheBridgeReadsAndWritesAnAgentsHarnessRows(t *testing.T) {
	store, fake := openThroughFakeBridge(t)
	harnesses, err := store.AgentHarnesses("claxon")
	if err != nil || len(harnesses) != 1 || harnesses[0].MaxTurns != 9 {
		t.Fatalf("harnesses %+v, %v", harnesses, err)
	}
	harnesses[0].MaxTurns = 12
	if err := store.UpsertAgentHarness("claxon", harnesses[0]); err != nil {
		t.Fatal(err)
	}
	if len(fake.posted) != 1 || fake.posted[0].MaxTurns != 12 || fake.posted[0].HarnessID != "inber" {
		t.Errorf("posted %+v", fake.posted)
	}
	if _, err := store.AgentHarnesses("no-such-agent"); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("unknown agent's harnesses: %v", err)
	}
	if err := store.UpsertAgentHarness("no-such-agent", agentstore.AgentHarness{HarnessID: "inber"}); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("unknown agent's upsert: %v", err)
	}
}

func TestOpenRefusesBothADatabaseAndABridge(t *testing.T) {
	client, err := llmbridgeclient.New("http://127.0.0.1:1", "token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (Location{DatabasePath: "/tmp/agents.db", Bridge: client}).Open(); err == nil {
		t.Error("Open with both a path and a bridge gave no error")
	}
}

func TestOpenFailsWhenTheBridgeRefusesTheToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"service_principal_token_revoked"}`, http.StatusUnauthorized)
	}))
	defer server.Close()
	client, err := llmbridgeclient.New(server.URL, "revoked")
	if err != nil {
		t.Fatal(err)
	}
	store, err := Location{Bridge: client}.Open()
	if err == nil || store != nil {
		t.Errorf("Open through a bridge answering 401 = %v, %v", store, err)
	}
}

func TestTheDatabaseStoreAnswersTheSameQuestions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.db")
	store, err := Location{DatabasePath: path}.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.AgentHarnesses("no-such-agent"); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("unknown agent's harnesses: %v", err)
	}
	if err := store.UpsertAgentHarness("no-such-agent", agentstore.AgentHarness{HarnessID: "inber"}); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("unknown agent's upsert: %v", err)
	}
}
