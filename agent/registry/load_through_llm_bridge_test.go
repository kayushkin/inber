package registry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kayushkin/inber/internal/agentstoreaccess"
	"github.com/kayushkin/inber/internal/llmbridgeclient"
)

// Through the bridge, the registry is built from GET /configs?harness=inber,
// the same configs agent-store's GetAllAgentConfigs gives from the file.
func TestLoadFromAgentStoreThroughTheBridgeBuildsTheSameRegistry(t *testing.T) {
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/agents":
			w.Write([]byte(`[]`))
		case r.URL.Path == "/configs" && r.URL.Query().Get("harness") == "inber":
			json.NewEncoder(w).Encode(map[string]any{
				"default": "claxon",
				"agents": []map[string]any{{
					"slug": "claxon", "name": "Claxon", "role": "orchestrator", "model": "claude-opus-5-5",
					"tools": []string{"shell"}, "soul": "Be direct.", "projects": "inber, dash",
					"max_turns": 40, "workspace": "/work/inber",
				}},
			})
		default:
			http.Error(w, "unexpected", http.StatusTeapot)
		}
	}))
	defer bridge.Close()
	client, err := llmbridgeclient.New(bridge.URL, "token")
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFromAgentStore(agentstoreaccess.Location{Bridge: client})
	if err != nil {
		t.Fatal(err)
	}
	claxon := cfg.Agents["claxon"]
	if cfg.Default != "claxon" || claxon == nil {
		t.Fatalf("registry %+v", cfg)
	}
	if claxon.Name != "Claxon" || claxon.Model != "claude-opus-5-5" || claxon.System != "Be direct." ||
		len(claxon.Projects) != 2 || claxon.Projects[1] != "dash" || claxon.Limits == nil || claxon.Limits.MaxTurns != 40 || claxon.Workspace != "/work/inber" {
		t.Errorf("claxon = %+v", claxon)
	}
}
