// Command inber-server starts the inber agent server daemon.
//
// Usage:
//
//	inber-server                  # default port :8200
//	inber-server --addr :9000     # custom port
//	inber-server --config gw.json # custom config file
//	inber-server --version        # print the commit this binary was built from
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kayushkin/inber/agent"
	"github.com/kayushkin/inber/agent/registry"
	"github.com/kayushkin/inber/internal/agentstoreaccess"
	"github.com/kayushkin/inber/internal/buildinfo"
	"github.com/kayushkin/inber/internal/llmbridgeclient"
	"github.com/kayushkin/inber/internal/modelstoreaccess"
	"github.com/kayushkin/inber/logger"
	"github.com/kayushkin/inber/server"
	"github.com/kayushkin/llm-bridge/servicesettings"
	toolstoretools "github.com/kayushkin/tool-store/tools"
)

// printBuild writes the binary's commit stamp to stdout and returns the exit
// code: 1 when there is no stamp, because then nothing ties the binary to a commit.
func printBuild(build buildinfo.Build) int {
	if build.Revision == "" {
		fmt.Fprintln(os.Stderr, "inber-server: this binary carries no vcs.revision stamp")
		return 1
	}
	fmt.Printf("revision=%s time=%s modified=%t\n", build.Revision, build.Time, build.Modified)
	return 0
}

func main() {
	addr := flag.String("addr", ":8200", "API listen address")
	configFile := flag.String("config", "", "Config file (JSON)")
	requireChecks := flag.String("require", "", "Comma-separated allowlist of selftest checks that are fatal at startup (nats,agent-store,workspace,anthropic-key). Unlisted checks are demoted to WARN. Empty = legacy default (agent-store only).")
	apiKeyFromAuthStore := flag.String("api-key-from-auth-store", "", "If non-empty, resolve ANTHROPIC_API_KEY from auth-store (AUTH_STORE_URL, default http://127.0.0.1:8303) at startup using this value as X-Auth-App. Requires AUTH_STORE_TOKEN.")
	printVersion := flag.Bool("version", false, "Print the commit this binary was built from, then exit. Exits 1 when the binary carries no commit stamp.")
	flag.Parse()

	if *printVersion {
		os.Exit(printBuild(buildinfo.Current()))
	}

	if err := run(*addr, *configFile, *requireChecks, *apiKeyFromAuthStore); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(addr, configFile, requireChecks, apiKeyApp string) error {
	settings, err := newSettingsRegistry(servicesettings.ProcessEnvironment())
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	providerCredentials := providerCredentialsFromSettings(settings)
	if apiKeyApp != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resolved, err := resolveAnthropicFromAuthStore(ctx, apiKeyApp, settings.String(settingAuthStoreURL), settings.String(settingAuthStoreToken))
		if err != nil {
			return fmt.Errorf("resolve anthropic credential: %w", err)
		}
		providerCredentials.Anthropic = resolved
	}

	// The one read of the whole environment: the egress redactor removes every
	// secret the process holds from provider requests, declared or not.
	agent.ArmEgressRedactor(os.Environ(), providerCredentials)

	bridge, err := llmBridgeFromSettings(settings)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	var cfg server.Config

	if configFile != "" {
		loaded, err := server.LoadConfig(configFile)
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		cfg = loaded
	} else {
		cfg = buildConfigFromRegistry(agentStoreLocation(settings, bridge))
	}

	cfg.ListenAddr = addr

	if requireChecks != "" {
		var checks []string
		for _, name := range strings.Split(requireChecks, ",") {
			name = strings.TrimSpace(name)
			if name != "" {
				checks = append(checks, name)
			}
		}
		cfg.RequireChecks = checks
	}

	applySettings(&cfg, settings, bridge)
	cfg.ProviderCredentials = providerCredentials

	g, err := server.New(cfg)
	if err != nil {
		return fmt.Errorf("create server: %w", err)
	}
	defer g.Close()

	// Ensure single instance.
	pidFile := server.NewPIDFile(g.DataDir())
	if err := pidFile.Acquire(); err != nil {
		return fmt.Errorf("pid file: %w", err)
	}
	defer pidFile.Release()

	if err := g.SelfTest(); err != nil {
		return fmt.Errorf("selftest: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		logger.WithComponent("server").Info("received shutdown signal", map[string]interface{}{
			"signal": sig.String(),
		})
		cancel()
	}()

	go func() {
		if err := g.ListenBus(ctx); err != nil && ctx.Err() == nil {
			logger.WithComponent("server").Error("bus listener stopped", map[string]interface{}{
				"error": err,
			})
		}
	}()

	return g.Serve(ctx)
}

// llmBridgeFromSettings is the bridge client INBER_LLM_BRIDGE_URL and
// INBER_LLM_BRIDGE_TOKEN_FILE describe, or nil when neither is set. One
// without the other, an unreadable token file, or a setting the bridge
// replaces (AGENT_STORE_PATH, SCHEDULER_URL, SCHEDULER_TOKEN) set beside them
// is an error: the server must not start half on the bridge and half on the
// files.
func llmBridgeFromSettings(settings *servicesettings.Registry) (*llmbridgeclient.Client, error) {
	bridgeURL := settings.String(settingLLMBridgeURL)
	tokenFile := settings.String(settingLLMBridgeTokenFile)
	if bridgeURL == "" && tokenFile == "" {
		return nil, nil
	}
	if bridgeURL == "" {
		return nil, fmt.Errorf("INBER_LLM_BRIDGE_TOKEN_FILE is set but INBER_LLM_BRIDGE_URL is not")
	}
	if tokenFile == "" {
		return nil, fmt.Errorf("INBER_LLM_BRIDGE_URL is set but INBER_LLM_BRIDGE_TOKEN_FILE is not")
	}
	var replaced []string
	for _, setting := range []struct{ key, variable string }{
		{settingAgentStorePath, "AGENT_STORE_PATH"},
		{settingSchedulerURL, "SCHEDULER_URL"},
		{settingSchedulerToken, "SCHEDULER_TOKEN"},
	} {
		if settings.String(setting.key) != "" {
			replaced = append(replaced, setting.variable)
		}
	}
	if len(replaced) > 0 {
		return nil, fmt.Errorf("INBER_LLM_BRIDGE_URL is set, so %s must be empty: the bridge replaces them", strings.Join(replaced, ", "))
	}
	token, err := llmbridgeclient.ReadServicePrincipalTokenFile(tokenFile)
	if err != nil {
		return nil, err
	}
	return llmbridgeclient.New(bridgeURL, token)
}

// agentStoreLocation is where agents are read: the bridge when there is one,
// and otherwise the database at AGENT_STORE_PATH ("" = agent-store's default).
func agentStoreLocation(settings *servicesettings.Registry, bridge *llmbridgeclient.Client) agentstoreaccess.Location {
	if bridge != nil {
		return agentstoreaccess.Location{Bridge: bridge}
	}
	return agentstoreaccess.Location{DatabasePath: settings.String(settingAgentStorePath)}
}

// applySettings lays the environment's settings over cfg. A set variable wins
// over the config file; an empty one leaves the file's value, and the bus falls
// back to defaultNatsURL when neither names one. bridge, from
// llmBridgeFromSettings, is nil unless the stores are read through
// llm-bridge-server.
func applySettings(cfg *server.Config, settings *servicesettings.Registry, bridge *llmbridgeclient.Client) {
	if natsURL := settings.String(settingNatsURL); natsURL != "" {
		cfg.NatsURL = natsURL
	} else if cfg.NatsURL == "" {
		cfg.NatsURL = defaultNatsURL
	}
	if busToken := settings.String(settingBusToken); busToken != "" {
		cfg.BusToken = busToken
	}
	cfg.AgentStore = agentStoreLocation(settings, bridge)
	cfg.ModelStore = modelstoreaccess.Location{Bridge: bridge}
	cfg.LogstackURL = settings.String(settingLogstackURL)
	cfg.InberServerURL = settings.String(settingInberServerURL)
	cfg.Blueprint = settings.Boolean(settingBlueprint)
	cfg.ToolConnections = toolstoretools.OutsideServiceConnections{
		Pinchtab:    toolstoretools.PinchtabConnection{BaseURL: settings.String(settingPinchtabURL), Token: settings.String(settingPinchtabToken)},
		BraveAPIKey: settings.String(settingBraveAPIKey),
		Scheduler:   toolstoretools.SchedulerConnection{BaseURL: settings.String(settingSchedulerURL), Token: settings.String(settingSchedulerToken)},
	}
	if bridge != nil {
		// The bridge serves the scheduler's /api/jobs at /scheduler/api/jobs.
		cfg.ToolConnections.Scheduler = toolstoretools.SchedulerConnection{BaseURL: bridge.BaseURL() + "/scheduler", Token: bridge.Token()}
	}
	cfg.SettingsHandler = settingsHandler(settings)
}

// providerCredentialsFromSettings is the four provider keys as the environment set
// them. main replaces the Anthropic one with auth-store's when
// --api-key-from-auth-store is given.
func providerCredentialsFromSettings(settings *servicesettings.Registry) agent.ProviderCredentials {
	return agent.ProviderCredentials{
		Anthropic:  settings.String(settingAnthropicKey),
		OpenAI:     settings.String(settingOpenAIKey),
		Google:     settings.String(settingGoogleKey),
		OpenRouter: settings.String(settingOpenRouterKey),

		OpenAICodexSubscriptionAuthFile: settings.String(settingOpenAICodexSubscriptionAuthFile),
	}
}

// buildConfigFromRegistry builds server config from agent-store at agentStore.
func buildConfigFromRegistry(agentStore agentstoreaccess.Location) server.Config {
	regCfg, err := registry.LoadFromAgentStore(agentStore)
	if err != nil {
		logger.WithComponent("server").Warn("could not load agents from agent-store", map[string]interface{}{
			"error":    err,
			"location": agentStore.String(),
		})
	}

	agents := make(map[string]server.AgentConfig)
	if err == nil && regCfg != nil && regCfg.Agents != nil {
		agents = server.AgentConfigsFromRegistry(regCfg)
	}

	defaultAgent := ""
	if regCfg != nil {
		defaultAgent = regCfg.Default
	}

	if len(agents) == 0 {
		logger.WithComponent("server").Warn("no agents found in registry, using defaults")
		agents["default"] = server.AgentConfig{
			Name:  "default",
			Model: "claude-sonnet-4-5-20250929",
		}
		defaultAgent = "default"
	}

	agentNames := make([]string, 0, len(agents))
	for name := range agents {
		agentNames = append(agentNames, name)
	}
	logger.WithComponent("server").Info("loaded agents from registry", map[string]interface{}{
		"count":   len(agents),
		"agents":  strings.Join(agentNames, ", "),
		"default": defaultAgent,
	})

	return server.Config{
		Agents:       agents,
		DefaultAgent: defaultAgent,
	}
}
