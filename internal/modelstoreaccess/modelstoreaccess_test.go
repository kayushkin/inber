package modelstoreaccess

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kayushkin/inber/internal/llmbridgeclient"
	modelstore "github.com/kayushkin/model-store"
)

// fakeModelRoutes answers /models/api/ the way llm-bridge-server's
// internal/agents/models handlers do, and counts the model-list calls.
type fakeModelRoutes struct {
	listCalls int
}

func (f *fakeModelRoutes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer token" {
		http.Error(w, "no token", http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/models/api/models":
		f.listCalls++
		json.NewEncoder(w).Encode([]modelstore.ModelStatus{
			{Model: modelstore.Model{ID: "claude-opus-5-5", Provider: "anthropic", MaxTokens: 200000, InputCost: 5, OutputCost: 25, Enabled: true, Priority: 2, Aliases: []string{"opus"}},
				Health: &modelstore.ModelHealth{Model: "claude-opus-5-5", ConsecutiveErr: 6, LastError: "imported, never cleared"}},
			{Model: modelstore.Model{ID: "gpt-5.5", Provider: "openai", Enabled: true, Priority: 1}},
			{Model: modelstore.Model{ID: "retired", Provider: "openai", Enabled: false, Priority: 0}},
		})
	case "/models/api/roles/balanced":
		json.NewEncoder(w).Encode(modelstore.Model{ID: "gpt-5.5", Provider: "openai"})
	default:
		if strings.HasPrefix(r.URL.Path, "/models/api/roles/") {
			http.Error(w, `{"error":"role not assigned"}`, http.StatusNotFound)
			return
		}
		http.Error(w, "unexpected "+r.URL.Path, http.StatusTeapot)
	}
}

func bridgeCatalog(t *testing.T) (*BridgeCatalog, *fakeModelRoutes) {
	t.Helper()
	fake := &fakeModelRoutes{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := llmbridgeclient.New(server.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := Location{Bridge: client}.Open()
	if err != nil {
		t.Fatal(err)
	}
	return catalog.(*BridgeCatalog), fake
}

func TestTheBridgeResolvesByIDThenAliasThenRole(t *testing.T) {
	catalog, _ := bridgeCatalog(t)
	for name, want := range map[string]string{"claude-opus-5-5": "claude-opus-5-5", "opus": "claude-opus-5-5", "balanced": "gpt-5.5"} {
		model, err := catalog.ResolveModel(name)
		if err != nil || model.ID != want {
			t.Errorf("ResolveModel(%q) = %+v, %v; want %s", name, model, err, want)
		}
	}
	opus, _ := catalog.ResolveModel("opus")
	if opus.Provider != "anthropic" || opus.MaxTokens != 200000 || opus.InputCost != 5 || opus.OutputCost != 25 {
		t.Errorf("opus = %+v", opus)
	}
	if _, err := catalog.ResolveModel("no-such-model"); err == nil || !strings.Contains(err.Error(), "model not found: no-such-model") {
		t.Errorf("an unknown model: %v", err)
	}
}

func TestTheBridgeCatalogReusesOneModelListForItsLifetime(t *testing.T) {
	catalog, fake := bridgeCatalog(t)
	now := time.Unix(1700000000, 0)
	catalog.now = func() time.Time { return now }
	catalog.list = nil
	fake.listCalls = 0

	for range 5 {
		if _, err := catalog.ResolveModel("opus"); err != nil {
			t.Fatal(err)
		}
	}
	if fake.listCalls != 1 {
		t.Errorf("five resolves inside the lifetime asked %d times, want 1", fake.listCalls)
	}
	now = now.Add(modelListLifetime)
	if _, err := catalog.ResolveModel("opus"); err != nil {
		t.Fatal(err)
	}
	if fake.listCalls != 2 {
		t.Errorf("a resolve after the lifetime did not ask again: %d calls", fake.listCalls)
	}
	if _, err := catalog.AllModelsWithStatus(); err != nil || fake.listCalls != 3 {
		t.Errorf("AllModelsWithStatus must ask the bridge each time: %d calls, %v", fake.listCalls, err)
	}
}

func TestTheBridgeCatalogFailsOverByPriorityAndReportsNoHealth(t *testing.T) {
	catalog, _ := bridgeCatalog(t)
	chain, err := catalog.FailoverChain()
	if err != nil {
		t.Fatal(err)
	}
	if len(chain) != 2 || chain[0].ID != "gpt-5.5" || chain[1].ID != "claude-opus-5-5" {
		t.Errorf("chain = %+v", chain)
	}
	// The bridge's health for opus says six errors; nothing ever clears them
	// through the bridge, so the catalog must not hand them to failover.
	health := catalog.GetHealth("claude-opus-5-5")
	if !health.IsUnknown() || health.Model != "claude-opus-5-5" {
		t.Errorf("health = %+v, want unknown", health)
	}
	catalog.RecordError("claude-opus-5-5", "boom")
	catalog.RecordSuccess("claude-opus-5-5", 10)

	statuses, err := catalog.AllModelsWithStatus()
	if err != nil || len(statuses) != 3 || statuses[0].Health.ConsecutiveErr != 6 {
		t.Errorf("AllModelsWithStatus passes the bridge's list through: %+v, %v", statuses, err)
	}
}

func TestOpenGivesANilCatalogWhenTheBridgeRefuses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "operator_route", http.StatusForbidden)
	}))
	defer server.Close()
	client, err := llmbridgeclient.New(server.URL, "token")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := Location{Bridge: client}.Open()
	if err == nil || catalog != nil {
		t.Errorf("Open = %v, %v; want a nil Catalog and an error", catalog, err)
	}
}
