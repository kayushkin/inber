package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kayushkin/inber/internal/agentstoreaccess"
	"github.com/kayushkin/inber/internal/modelstoreaccess"
	"github.com/kayushkin/inber/server"
	"github.com/kayushkin/llm-bridge/servicesettings"
	toolstoretools "github.com/kayushkin/tool-store/tools"
)

func settingsFrom(t *testing.T, environment map[string]string) *servicesettings.Registry {
	t.Helper()
	registry, err := newSettingsRegistry(servicesettings.MapEnvironment(environment))
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func tokenFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "inber-server.env")
	if err := os.WriteFile(path, []byte("LLM_BRIDGE_URL=http://127.0.0.1:8160\nLLM_BRIDGE_SERVICE_PRINCIPAL_TOKEN=service-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// With neither setting, the server reads the files exactly as before: no
// bridge, agent-store at AGENT_STORE_PATH, model-store's own file, and the
// scheduler tool at SCHEDULER_URL.
func TestWithoutTheBridgeSettingsTheServerOpensTheFilesAsBefore(t *testing.T) {
	settings := settingsFrom(t, map[string]string{"AGENT_STORE_PATH": "/tmp/agents.db", "SCHEDULER_URL": "http://scheduler:2"})
	bridge, err := llmBridgeFromSettings(settings)
	if err != nil || bridge != nil {
		t.Fatalf("llmBridgeFromSettings = %v, %v; want nil, nil", bridge, err)
	}
	var cfg server.Config
	applySettings(&cfg, settings, bridge)
	if cfg.AgentStore != (agentstoreaccess.Location{DatabasePath: "/tmp/agents.db"}) || cfg.ModelStore != (modelstoreaccess.Location{}) {
		t.Errorf("agent-store %+v, model-store %+v", cfg.AgentStore, cfg.ModelStore)
	}
	if cfg.ToolConnections.Scheduler != (toolstoretools.SchedulerConnection{BaseURL: "http://scheduler:2"}) {
		t.Errorf("scheduler %+v", cfg.ToolConnections.Scheduler)
	}
}

func TestWithTheBridgeSettingsEveryAbsorbedStoreGoesThroughTheBridge(t *testing.T) {
	settings := settingsFrom(t, map[string]string{
		"INBER_LLM_BRIDGE_URL":        "http://127.0.0.1:8160/",
		"INBER_LLM_BRIDGE_TOKEN_FILE": tokenFile(t),
	})
	bridge, err := llmBridgeFromSettings(settings)
	if err != nil || bridge == nil {
		t.Fatalf("llmBridgeFromSettings = %v, %v", bridge, err)
	}
	var cfg server.Config
	applySettings(&cfg, settings, bridge)
	if cfg.AgentStore.Bridge != bridge || cfg.AgentStore.DatabasePath != "" || cfg.ModelStore.Bridge != bridge {
		t.Errorf("agent-store %+v, model-store %+v", cfg.AgentStore, cfg.ModelStore)
	}
	want := toolstoretools.SchedulerConnection{BaseURL: "http://127.0.0.1:8160/scheduler", Token: "service-token"}
	if cfg.ToolConnections.Scheduler != want {
		t.Errorf("scheduler %+v, want %+v", cfg.ToolConnections.Scheduler, want)
	}
}

func TestHalfABridgeOrABridgeBesideTheSettingsItReplacesStopsTheServer(t *testing.T) {
	file := tokenFile(t)
	for name, environment := range map[string]map[string]string{
		"address without a token file":  {"INBER_LLM_BRIDGE_URL": "http://127.0.0.1:8160"},
		"token file without an address": {"INBER_LLM_BRIDGE_TOKEN_FILE": file},
		"token file that is missing":    {"INBER_LLM_BRIDGE_URL": "http://127.0.0.1:8160", "INBER_LLM_BRIDGE_TOKEN_FILE": filepath.Join(t.TempDir(), "missing.env")},
		"agent-store path beside it":    {"INBER_LLM_BRIDGE_URL": "http://127.0.0.1:8160", "INBER_LLM_BRIDGE_TOKEN_FILE": file, "AGENT_STORE_PATH": "/tmp/agents.db"},
		"scheduler address beside it":   {"INBER_LLM_BRIDGE_URL": "http://127.0.0.1:8160", "INBER_LLM_BRIDGE_TOKEN_FILE": file, "SCHEDULER_URL": "http://scheduler:2"},
		"scheduler token beside it":     {"INBER_LLM_BRIDGE_URL": "http://127.0.0.1:8160", "INBER_LLM_BRIDGE_TOKEN_FILE": file, "SCHEDULER_TOKEN": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			bridge, err := llmBridgeFromSettings(settingsFrom(t, environment))
			if err == nil || bridge != nil {
				t.Fatalf("llmBridgeFromSettings = %v, %v; want an error", bridge, err)
			}
			if strings.Contains(err.Error(), "service-token") {
				t.Errorf("the error printed the token: %v", err)
			}
		})
	}
}

// GET /settings must never show the token, and the token file is a path, not
// a secret, so it may.
func TestTheBridgeSettingsAreDeclaredWithTheirKinds(t *testing.T) {
	kinds := map[string]string{}
	for _, definition := range settingDefinitions() {
		kinds[definition.EnvironmentVariable] = string(definition.Kind)
	}
	if kinds["INBER_LLM_BRIDGE_URL"] != "wiring" || kinds["INBER_LLM_BRIDGE_TOKEN_FILE"] != "path" {
		t.Errorf("kinds: %v", kinds)
	}
}
