package server

// api_bridge.go implements llm-bridge-compatible endpoints so that the
// llm-bridge frontend can drive inber directly.
//
// These endpoints live alongside the existing /api/* routes and translate
// between inber's internal types and the llm-bridge canonical msg types.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/kayushkin/inber/agent"
	"github.com/kayushkin/llm-bridge/msg"
)

// ---------------------------------------------------------------------------
// GET /health — llm-bridge format
// ---------------------------------------------------------------------------

type bridgeHealthResponse struct {
	Status    string                `json:"status"`
	Harnesses []bridgeHarnessStatus `json:"harnesses"`
	Sessions  bridgeSessionCounts   `json:"sessions"`
}

type bridgeHarnessStatus struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Binary    string `json:"binary,omitempty"`
}

type bridgeSessionCounts struct {
	Running   int `json:"running"`
	Idle      int `json:"idle"`
	Completed int `json:"completed"`
}

func (g *Server) handleBridgeHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	running, idle, completed := g.countSessionsByState()

	status := "ok"
	g.mu.RLock()
	lastErrAt := g.lastErrorAt
	g.mu.RUnlock()
	if !lastErrAt.IsZero() && time.Since(lastErrAt) < 5*time.Minute {
		status = "degraded"
	}

	jsonResponse(w, bridgeHealthResponse{
		Status: status,
		Harnesses: []bridgeHarnessStatus{
			{Name: "inber", Available: true},
		},
		Sessions: bridgeSessionCounts{
			Running:   running,
			Idle:      idle,
			Completed: completed,
		},
	})
}

// ---------------------------------------------------------------------------
// GET /harnesses
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeHarnesses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jsonResponse(w, []bridgeHarnessStatus{
		{Name: "inber", Available: true},
	})
}

// ---------------------------------------------------------------------------
// GET /sessions  — list
// POST /sessions — create
// ---------------------------------------------------------------------------

// bridgeSession mirrors llm-bridge's ManagedSession JSON shape (3-ID model).
type bridgeSession struct {
	SessionID   string    `json:"session_id"`
	HarnessID   string    `json:"harness_id,omitempty"`
	DisplayName string    `json:"display_name"`
	Harness     string    `json:"harness"`
	State       string    `json:"state"`
	AgentID     string    `json:"agent_id,omitempty"`
	SpawnerID   string    `json:"spawner_id,omitempty"`
	ParentID    string    `json:"parent_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func sessionInfoToBridge(s *SessionInfo) bridgeSession {
	return bridgeSession{
		SessionID:   s.Key,
		HarnessID:   s.Key,
		DisplayName: s.Agent,
		Harness:     "inber",
		State:       s.Status.String(),
		ParentID:    s.ParentKey,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.LastActive,
	}
}

func (g *Server) handleBridgeSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sessions := g.ListSessions()
		result := make([]bridgeSession, 0, len(sessions))
		for _, s := range sessions {
			result = append(result, sessionInfoToBridge(s))
		}
		jsonResponse(w, result)

	case http.MethodPost:
		var req struct {
			Harness     string `json:"harness"`
			DisplayName string `json:"display_name,omitempty"`
			AgentID     string `json:"agent_id,omitempty"`
			AutoStart   bool   `json:"auto_start,omitempty"`
			// SystemPrompt is llm-bridge's host and project prompt. It leads
			// the agent's own system prompt; see
			// engine.EngineConfig.InjectedSystemPrompt.
			SystemPrompt string `json:"system_prompt,omitempty"`
			// Model is the model llm-bridge chose for the session. It
			// outranks the agent's own; see SetSessionSelectedModel.
			Model string `json:"model,omitempty"`
			// MCPServers is the session's MCP servers, in Claude Code's
			// mcpServers shape (session_mcp.go). SessionEnvironment is the
			// environment values that belong to the session, for its shell
			// commands and MCP servers (session_environment.go).
			MCPServers         json.RawMessage   `json:"mcp_servers,omitempty"`
			SessionEnvironment map[string]string `json:"session_environment,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}

		agentName := req.AgentID
		if agentName == "" {
			agentName = g.config.DefaultAgent
		}
		if _, ok := g.GetAgentConfig(agentName); !ok {
			jsonError(w, fmt.Sprintf("unknown agent: %s", agentName), http.StatusBadRequest)
			return
		}

		sessionKey := fmt.Sprintf("agent:%s:bridge-%d", agentName, time.Now().UnixNano())
		// Checked before the session is recorded, so a server inber cannot
		// start refuses the create rather than the first message.
		var mcpConfig *sessionMCPConfig
		if len(req.MCPServers) > 0 {
			parsed, err := parseSessionMCPConfig(req.MCPServers)
			if err != nil {
				jsonError(w, err.Error(), http.StatusBadRequest)
				return
			}
			mcpConfig = parsed
		}
		if err := g.store.UpsertSession(sessionKey, agentName, "main", SessionLineage{}, nil); err != nil {
			jsonError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if req.SystemPrompt != "" {
			if err := g.store.SetSessionInjectedSystemPrompt(sessionKey, req.SystemPrompt); err != nil {
				jsonError(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if req.Model != "" {
			if err := g.store.SetSessionSelectedModel(sessionKey, req.Model); err != nil {
				jsonError(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if req.SessionEnvironment != nil {
			g.recordSessionEnvironment(sessionKey, req.SessionEnvironment)
		}
		if mcpConfig != nil {
			g.mcpConfigs.Store(sessionKey, mcpConfig)
		}

		now := time.Now()
		sess := bridgeSession{
			SessionID:   sessionKey,
			DisplayName: req.DisplayName,
			Harness:     "inber",
			State:       string(msg.SessionIdle),
			AgentID:     agentName,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if sess.DisplayName == "" {
			sess.DisplayName = agentName
		}

		w.WriteHeader(http.StatusCreated)
		jsonResponse(w, sess)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// ---------------------------------------------------------------------------
// /sessions/{id} sub-routes
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeSessionRouter(w http.ResponseWriter, r *http.Request) {
	// Strip "/sessions/" prefix and parse the rest.
	rest := strings.TrimPrefix(r.URL.Path, "/sessions/")
	if rest == "" {
		jsonError(w, "session id required", http.StatusBadRequest)
		return
	}

	// Split into id and action.
	id, action, _ := strings.Cut(rest, "/")

	switch action {
	case "":
		g.handleBridgeGetSession(w, r, id)
	case "send":
		g.handleBridgeSend(w, r, id)
	case "events":
		g.handleBridgeEvents(w, r, id)
	case "history":
		g.handleBridgeHistory(w, r, id)
	case "stop":
		g.handleBridgeStop(w, r, id)
	case "interrupt":
		g.handleBridgeInterrupt(w, r, id)
	case "resume":
		g.handleBridgeResume(w, r, id)
	case "fork":
		g.handleBridgeFork(w, r, id)
	case "config":
		g.handleBridgeConfig(w, r, id)
	case "compact":
		g.handleBridgeCompact(w, r, id)
	case "discover":
		g.handleBridgeDiscover(w, r, id)
	case "messages":
		g.handleBridgeMessages(w, r, id)
	default:
		jsonError(w, "unknown action", http.StatusNotFound)
	}
}

// GET /sessions/{id}
func (g *Server) handleBridgeGetSession(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}
	s := val.(*Session)
	s.mu.Lock()
	info := &SessionInfo{
		Key:        s.Key,
		Agent:      s.AgentName,
		Status:     s.Status,
		SpawnDepth: s.SpawnDepth,
		ParentKey:  s.ParentKey,
		Children:   s.Children,
		CreatedAt:  s.CreatedAt,
		LastActive: s.LastActive,
		Messages:   len(s.Engine.Messages),
	}
	s.mu.Unlock()
	jsonResponse(w, sessionInfoToBridge(info))
}

// POST /sessions/{id}/send
func (g *Server) handleBridgeSend(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		jsonError(w, "message required", http.StatusBadRequest)
		return
	}

	// Resolve the agent this session belongs to. Getting it wrong runs the next
	// turn of someone else's conversation under someone else's agent, so an
	// unresolvable session is refused rather than routed to the default agent.
	agentName, err := g.agentForSession(id)
	if err != nil {
		jsonError(w, fmt.Sprintf("resolve agent for session %s: %v", id, err), http.StatusInternalServerError)
		return
	}
	if agentName == "" {
		jsonError(w, fmt.Sprintf("no agent recorded for session %s", id), http.StatusNotFound)
		return
	}

	// Build a RunRequest targeting this specific session.
	runReq := RunRequest{
		Agent:      agentName,
		Message:    req.Message,
		SessionKey: id,
	}

	// If the client wants SSE, stream bridge-format events.
	if r.Header.Get("Accept") == "text/event-stream" {
		g.handleBridgeSendStream(w, r, runReq)
		return
	}

	// Synchronous: run and return a bridge-format result event.
	resp, err := g.Run(r.Context(), runReq)
	if err != nil {
		g.logError(agentName, "bridge", req.Message, err)
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	jsonResponse(w, map[string]string{"status": "sent", "text": resp.Text})
}

// handleBridgeSendStream streams msg.Event over SSE.
func (g *Server) handleBridgeSendStream(w http.ResponseWriter, r *http.Request, req RunRequest) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		jsonError(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	err := g.Stream(r.Context(), req, func(event StreamEvent) {
		bridgeEvent := streamEventToBridge(event, req.SessionKey)
		data, _ := json.Marshal(bridgeEvent)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", bridgeEvent.Type, data)
		flusher.Flush()
	})
	if err != nil {
		g.logError(req.Agent, "bridge-stream", req.Message, err)
		errEvent := msg.Event{
			Type:            msg.EventError,
			Harness:         "inber",
			BridgeSessionID: req.SessionKey,
			Timestamp:       time.Now(),
			Error:           &msg.ErrorEvent{Message: err.Error()},
		}
		data, _ := json.Marshal(errEvent)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.EventError, data)
		flusher.Flush()
	}
}

// GET /sessions/{id}/events — persistent SSE subscription
func (g *Server) handleBridgeEvents(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		jsonError(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// Create a channel to receive events from this session.
	events := make(chan StreamEvent, 100)
	sess := val.(*Session)

	// Wrap the session's existing onEvent to fan out to our subscriber.
	sess.mu.Lock()
	origOnEvent := sess.onEvent
	sess.onEvent = func(e StreamEvent) {
		if origOnEvent != nil {
			origOnEvent(e)
		}
		select {
		case events <- e:
		default:
		}
	}
	sess.updateHooks()
	sess.mu.Unlock()

	defer func() {
		sess.mu.Lock()
		sess.onEvent = origOnEvent
		sess.updateHooks()
		sess.mu.Unlock()
	}()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				w.Write([]byte("event: close\ndata: {}\n\n"))
				flusher.Flush()
				return
			}
			bridgeEvent := streamEventToBridge(event, id)
			data, _ := json.Marshal(bridgeEvent)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", bridgeEvent.Type, data)
			flusher.Flush()
		}
	}
}

// GET /sessions/{id}/history
func (g *Server) handleBridgeHistory(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows, err := g.store.RecentRequests(id, 100)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert request history to msg.Event list.
	var events []json.RawMessage
	for _, row := range rows {
		// User message event.
		if row.InputText != nil && *row.InputText != "" {
			userEvent := msg.Event{
				Type:            "user_message",
				Harness:         "inber",
				BridgeSessionID: id,
				Timestamp:       timeOrNow(row.StartedAt),
				Result:          &msg.ResultEvent{Text: *row.InputText},
			}
			if data, err := json.Marshal(userEvent); err == nil {
				events = append(events, data)
			}
		}

		// Assistant result event.
		if row.OutputText != nil && *row.OutputText != "" {
			resultEvent := msg.Event{
				Type:            msg.EventResult,
				Harness:         "inber",
				BridgeSessionID: id,
				Timestamp:       timeOrNow(row.CompletedAt),
				Result: &msg.ResultEvent{
					Text:     *row.OutputText,
					NumTurns: row.Turns,
					Usage: msg.TokenUsage{
						InputTokens:      row.InputTokens,
						OutputTokens:     row.OutputTokens,
						CacheReadTokens:  row.CacheReadTokens,
						CacheWriteTokens: row.CacheWriteTokens,
					},
					Cost: &msg.Cost{TotalUSD: row.Cost},
				},
			}
			if data, err := json.Marshal(resultEvent); err == nil {
				events = append(events, data)
			}
		}
	}

	if events == nil {
		events = []json.RawMessage{}
	}
	jsonResponse(w, events)
}

// POST /sessions/{id}/stop
func (g *Server) handleBridgeStop(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := g.StopSession(id); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	jsonResponse(w, bridgeSession{
		SessionID: id,
		Harness:   "inber",
		State:     string(msg.SessionAborted),
	})
}

// POST /sessions/{id}/interrupt
func (g *Server) handleBridgeInterrupt(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := g.InterruptSession(id); err != nil {
		jsonError(w, err.Error(), http.StatusNotFound)
		return
	}

	jsonResponse(w, bridgeSession{
		SessionID: id,
		Harness:   "inber",
		State:     string(msg.SessionIdle),
	})
}

// ---------------------------------------------------------------------------
// POST /sessions/{id}/resume — reconnect to an idle session
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeResume(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// llm-bridge resolves the prompt afresh at every spawn, so a resume carries
	// the current text. Absent leaves what was recorded; present, even empty,
	// replaces it, because the bridge sent what it now resolves.
	var req struct {
		SystemPrompt       *string           `json:"system_prompt,omitempty"`
		Model              string            `json:"model,omitempty"`
		MCPServers         json.RawMessage   `json:"mcp_servers,omitempty"`
		SessionEnvironment map[string]string `json:"session_environment,omitempty"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			jsonError(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}
	if req.SystemPrompt != nil {
		if err := g.store.SetSessionInjectedSystemPrompt(id, *req.SystemPrompt); err != nil {
			jsonError(w, err.Error(), http.StatusNotFound)
			return
		}
	}
	// A resume carries the session's environment with a fresh token
	// (llm-bridge mints one at every spawn and refuses the last) and the MCP
	// servers it resolved now. The shell reads the environment at each
	// command; a live session's MCP servers restart with it; a session not
	// loaded starts them when it is rebuilt.
	var mcpConfig *sessionMCPConfig
	if len(req.MCPServers) > 0 {
		parsed, err := parseSessionMCPConfig(req.MCPServers)
		if err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		mcpConfig = parsed
	}
	if req.SessionEnvironment != nil {
		g.recordSessionEnvironment(id, req.SessionEnvironment)
	}
	if mcpConfig != nil {
		g.mcpConfigs.Store(id, mcpConfig)
	}
	if req.SessionEnvironment != nil || mcpConfig != nil {
		if err := g.restartLiveSessionMCPServers(id); err != nil {
			jsonError(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	// A model on a resume is the one llm-bridge chose at this spawn. Absent
	// leaves the recorded one; there is no "no model" to set.
	if req.Model != "" {
		if err := g.store.SetSessionSelectedModel(id, req.Model); err != nil {
			jsonError(w, err.Error(), http.StatusNotFound)
			return
		}
	}

	// If the session is already loaded, just return it.
	if val, ok := g.sessions.Load(id); ok {
		s := val.(*Session)
		s.mu.Lock()
		if req.SystemPrompt != nil {
			s.Engine.SetInjectedSystemPrompt(*req.SystemPrompt)
		}
		if req.Model != "" {
			s.Engine.SetModel(req.Model)
		}
		info := sessionInfoToBridge(&SessionInfo{
			Key:        s.Key,
			Agent:      s.AgentName,
			Status:     s.Status,
			SpawnDepth: s.SpawnDepth,
			ParentKey:  s.ParentKey,
			Children:   s.Children,
			CreatedAt:  s.CreatedAt,
			LastActive: s.LastActive,
			Messages:   len(s.Engine.Messages),
		})
		s.mu.Unlock()
		jsonResponse(w, info)
		return
	}

	// Not loaded — try to recreate from persisted messages. The agent comes from
	// the row written when the session was created: rebuilding a spawned child
	// under the agent its key names would rebuild it as its parent, and load the
	// child's transcript into the parent's system prompt, model and workspace.
	agentName, err := g.agentForSession(id)
	if err != nil {
		jsonError(w, fmt.Sprintf("resolve agent for session %s: %v", id, err), http.StatusInternalServerError)
		return
	}
	if agentName == "" {
		jsonError(w, fmt.Sprintf("no agent recorded for session %s", id), http.StatusBadRequest)
		return
	}
	ac, ok := g.GetAgentConfig(agentName)
	if !ok {
		jsonError(w, fmt.Sprintf("unknown agent: %s", agentName), http.StatusBadRequest)
		return
	}

	sess, err := g.createSession(r.Context(), id, agentName, ac, RunRequest{}, nil)
	if err != nil {
		// A session whose forge worktree has been cleaned up is refused rather
		// than rebuilt in the agent's ordinary repository: its whole
		// conversation is about the worktree, and every filesystem tool would
		// resolve against this host's live checkout of the same repository.
		if errors.Is(err, ErrWorkspaceGone) {
			jsonError(w, fmt.Sprintf("cannot resume session %s: %v", id, err), http.StatusConflict)
			return
		}
		jsonError(w, fmt.Sprintf("resume failed: %v", err), http.StatusInternalServerError)
		return
	}

	actual, loaded := g.sessions.LoadOrStore(id, sess)
	if loaded {
		sess.close()
		sess = actual.(*Session)
	}

	jsonResponse(w, sessionInfoToBridge(&SessionInfo{
		Key:        sess.Key,
		Agent:      sess.AgentName,
		Status:     sess.Status,
		CreatedAt:  sess.CreatedAt,
		LastActive: sess.LastActive,
		Messages:   len(sess.Engine.Messages),
	}))
}

// ---------------------------------------------------------------------------
// POST /sessions/{id}/fork — branch a conversation
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeFork(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}
	parent := val.(*Session)

	var req struct {
		DisplayName string `json:"display_name,omitempty"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	childKey, err := g.mintChildSessionKey(id)
	if err != nil {
		jsonError(w, fmt.Sprintf("fork failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer g.releaseSessionKeyReservation(childKey)

	agentName := parent.AgentName
	ac, _ := g.GetAgentConfig(agentName)

	child, err := g.forkSession(r.Context(), parent, childKey, agentName, ac, nil)
	if err != nil {
		jsonError(w, fmt.Sprintf("fork failed: %v", err), http.StatusInternalServerError)
		return
	}

	g.sessions.Store(childKey, child)
	// forkSession has already set the child's lineage; record it, so the fork is
	// still a child of this parent after a restart.
	g.recordChildSession(child, agentName, "fork")

	// Track as child of parent.
	parent.mu.Lock()
	parent.Children = append(parent.Children, childKey)
	parent.mu.Unlock()

	displayName := req.DisplayName
	if displayName == "" {
		displayName = agentName + " (fork)"
	}

	w.WriteHeader(http.StatusCreated)
	jsonResponse(w, bridgeSession{
		SessionID:   childKey,
		DisplayName: displayName,
		Harness:     "inber",
		State:       string(msg.SessionIdle),
		AgentID:     agentName,
		ParentID:    id,
		CreatedAt:   child.CreatedAt,
		UpdatedAt:   child.LastActive,
	})
}

// ---------------------------------------------------------------------------
// POST /sessions/{id}/config — update model, effort, tools, budget
// ---------------------------------------------------------------------------

// ConfigRequest is the body of POST /sessions/{id}/config. Every field is
// optional and an omitted one leaves that setting alone.
//
// DisabledTools is a slice rather than a bool-per-tool for one reason worth
// stating: it is the whole set, so sending it with no entries is how a caller
// re-enables everything. That makes the nil/empty distinction load-bearing —
// absent means "do not touch the tool set", `[]` means "disable nothing" — and
// it is why the handler tests this field for nil rather than for length.
//
// That is also why the field carries no omitempty: the tag cannot tell an empty
// slice from a nil one and drops both, so a caller that marshals this struct to
// build the request would send `{}` for the very request the handler was
// written to honor. llm-bridge's msg.ConfigSessionRequest — the type
// bridge-server re-marshals on the way here — had exactly that tag, and the
// re-enable-everything request arrived at this handler as an absent field.
type ConfigRequest struct {
	Model         string   `json:"model,omitempty"`
	Effort        string   `json:"effort,omitempty"` // "high", "medium", "low" or raw token count
	DisabledTools []string `json:"disabled_tools"`
	MaxBudget     int      `json:"max_budget,omitempty"` // max input tokens
}

func (g *Server) handleBridgeConfig(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}
	s := val.(*Session)

	var req ConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	// Refuse a bad effort before changing anything, so a refused request
	// leaves the session exactly as it was rather than half-applied.
	var thinkingBudget int64
	if req.Effort != "" {
		budget, err := thinkingBudgetForEffort(req.Effort)
		if err != nil {
			jsonError(w, err.Error(), http.StatusBadRequest)
			return
		}
		thinkingBudget = budget
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if req.Model != "" {
		s.Engine.SetModel(req.Model)
	}

	if req.Effort != "" {
		s.Engine.SetThinkingBudget(thinkingBudget)
	}

	// nil, not length: an explicit empty list is the request that re-enables
	// every tool, and a length test discards it as if the field were absent.
	if req.DisabledTools != nil {
		s.Engine.SetDisabledTools(req.DisabledTools)
	}

	if req.MaxBudget > 0 && s.Engine.Guard != nil {
		s.Engine.Guard.SetMaxInputTokens(req.MaxBudget)
	}

	jsonResponse(w, map[string]string{
		"status": "updated",
		"model":  s.Engine.Model,
	})
}

// ---------------------------------------------------------------------------
// POST /sessions/{id}/compact — compress conversation context
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeCompact(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}
	s := val.(*Session)

	// summary is the caller's instruction for what the compaction must keep
	// (llm-bridge-server's CompactParams.Summary). A body that does not decode
	// is refused: accepting it would run a compaction that silently drops the
	// instruction the caller sent. No body at all is a compaction with none.
	var req struct {
		Summary string `json:"summary,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		jsonError(w, fmt.Sprintf("invalid compact request body: %v", err), http.StatusBadRequest)
		return
	}

	// A compaction rewrites the conversation, so it is a WRITER of the same
	// slice the turn appends to — not a reader of it. Running one against a
	// session whose turn is in flight puts two writers on Engine.Messages from
	// two goroutines: this handler's, and the queue goroutine inside
	// Session.turn, which releases s.mu before calling Engine.RunTurn and holds
	// nothing for the length of the turn. `go test -race` reports it, and the
	// damage it reports is real — summarizeIfNeeded replaces the whole slice
	// while the turn is appending a tool result to it, so whichever write lands
	// second silently discards the other. The half that loses can be the turn's,
	// leaving a tool_use whose tool_result never arrives.
	//
	// So it is refused, the same way releaseSession refuses to close a session
	// out from under a running turn. Refusing is not a lesser fix than
	// serializing: compaction summarizes the conversation, and there is no
	// meaningful summary of a turn that is still being written.
	//
	// The test is inside the same hold of s.mu as the compaction on purpose.
	// Session.turn takes s.mu to set Status = Running before it starts, so a
	// turn cannot begin between the two — checking and then unlocking would
	// leave exactly the window this exists to close.
	s.mu.Lock()
	if s.Status == Running {
		s.mu.Unlock()
		jsonError(w, fmt.Sprintf("cannot compact session %s: a turn is in flight", id), http.StatusConflict)
		return
	}
	before := len(s.Engine.Messages)
	removed, err := s.Engine.CompactContext(r.Context(), req.Summary)
	after := len(s.Engine.Messages)

	// Persist before reporting the error: a compaction can fail at the summary and
	// still have pruned, and the durable copy has to match what the engine now holds.
	//
	// It happens inside the same hold of s.mu as the compaction, which is what
	// makes the read of the conversation safe rather than merely locked. Between
	// unlocking and persisting, a turn is free to start — Session.turn takes
	// s.mu, sets Running and lets go — and then the persister marshals the very
	// slice that turn is appending to. That is a live data race, not a
	// theoretical one; it is what `go test -race` reported here after the
	// refusal above was added and before this hold was widened.
	g.persistSessionStateLocked(s)
	s.mu.Unlock()

	if err != nil {
		jsonError(w, fmt.Sprintf("compact failed: %v", err), http.StatusInternalServerError)
		return
	}

	jsonResponse(w, map[string]any{
		"status":           "compacted",
		"messages_before":  before,
		"messages_after":   after,
		"messages_removed": removed,
	})
}

// ---------------------------------------------------------------------------
// GET /sessions/{id}/discover — find stored sessions for this agent
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeDiscover(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agentName, err := g.agentForSession(id)
	if err != nil {
		jsonError(w, fmt.Sprintf("resolve agent for session %s: %v", id, err), http.StatusInternalServerError)
		return
	}

	// List all stored sessions and filter by agent.
	rows, err := g.store.ListSessions("")
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var filtered []any
	for _, row := range rows {
		if agentName == "" || row.Agent == agentName {
			filtered = append(filtered, row)
		}
	}
	if filtered == nil {
		filtered = []any{}
	}

	jsonResponse(w, filtered)
}

// ---------------------------------------------------------------------------
// GET /sessions/{id}/messages — materialized message list
// ---------------------------------------------------------------------------

func (g *Server) handleBridgeMessages(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	val, ok := g.sessions.Load(id)
	if !ok {
		jsonError(w, "session not found", http.StatusNotFound)
		return
	}
	s := val.(*Session)

	s.mu.Lock()
	msgs := s.Engine.Messages
	s.mu.Unlock()

	// Return a lightweight materialized view.
	type materializedMsg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	var result []materializedMsg
	for _, m := range msgs {
		text := extractMessageText(m)
		result = append(result, materializedMsg{
			Role:    string(m.Role),
			Content: text,
		})
	}

	jsonResponse(w, result)
}

// ---------------------------------------------------------------------------
// Type conversion helpers
// ---------------------------------------------------------------------------

// extractMessageText extracts the text content from an anthropic MessageParam.
func extractMessageText(m anthropic.MessageParam) string {
	var parts []string
	for _, block := range m.Content {
		if block.OfText != nil {
			parts = append(parts, block.OfText.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// thinkingBudgetForEffort turns a config request's effort into the thinking
// budget the session's requests will carry: "high", "medium" and "low", or a
// raw token count. It refuses, rather than adjusts, a value no request could
// be sent with:
//
//   - text that is neither a level nor a whole number. This used to set a
//     budget of 0 and answer 200, so a typo switched thinking off unseen.
//   - a negative count.
//   - a budget not below agent.RequestMaxTokens. Anthropic rejects such a
//     request, and the budget lasts for the session, so accepting it made
//     every later turn on the session fail. "high" (32000) is one of these
//     until requests carry a max_tokens from the model (todo 79b8f9e5).
func thinkingBudgetForEffort(effort string) (int64, error) {
	var budget int64
	switch effort {
	case "high":
		budget = 32000
	case "medium":
		budget = 10000
	case "low":
		budget = 0
	default:
		n, err := strconv.ParseInt(effort, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("effort %q is not high, medium, low or a whole number of tokens", effort)
		}
		if n < 0 {
			return 0, fmt.Errorf("effort %q is a negative thinking budget", effort)
		}
		budget = n
	}
	if budget >= agent.RequestMaxTokens {
		return 0, fmt.Errorf("effort %q asks for a %d-token thinking budget, and every request carries max_tokens %d; Anthropic requires max_tokens above the budget, so every turn would fail",
			effort, budget, agent.RequestMaxTokens)
	}
	return budget, nil
}

// streamEventToBridge converts inber's StreamEvent to llm-bridge's msg.Event.
func streamEventToBridge(e StreamEvent, sessionID string) msg.Event {
	bridgeEvent := msg.Event{
		Harness:         "inber",
		BridgeSessionID: sessionID,
		Timestamp:       time.Now(),
	}

	switch e.Kind {
	case "delta":
		bridgeEvent.Type = msg.EventStream
		bridgeEvent.Stream = &msg.HarnessStream{
			MessageID: e.MessageID,
			Delta: &msg.BlockDelta{
				Type: msg.DeltaText,
				Text: e.Text,
			},
		}

	case "thinking":
		bridgeEvent.Type = msg.EventThinking
		bridgeEvent.Thinking = &msg.ThinkingEvent{Text: e.Text}

	case "tool_call":
		bridgeEvent.Type = msg.EventToolCall
		bridgeEvent.ToolCall = &msg.ToolCallEvent{
			ToolID:    e.ToolID,
			Name:      e.Tool,
			Input:     json.RawMessage(e.Text),
			MessageID: e.MessageID,
		}

	case "tool_result":
		bridgeEvent.Type = msg.EventToolResult
		bridgeEvent.ToolResult = &msg.ToolResultEvent{
			ToolID:    e.ToolID,
			Name:      e.Tool,
			Output:    e.Text,
			MessageID: e.MessageID,
		}

	case "done":
		bridgeEvent.Type = msg.EventResult
		result := &msg.ResultEvent{Text: e.Text}
		if data, ok := e.Data.(map[string]any); ok {
			if tokens, ok := data["tokens"].(TokenUsage); ok {
				result.Usage = msg.TokenUsage{
					InputTokens:      tokens.Input,
					OutputTokens:     tokens.Output,
					CacheReadTokens:  tokens.CacheRead,
					CacheWriteTokens: tokens.CacheWrite,
				}
				result.Cost = &msg.Cost{TotalUSD: tokens.Cost}
			}
			if ms, ok := data["duration_ms"].(int64); ok {
				result.DurationMS = ms
			}
		}
		bridgeEvent.Result = result

	case "status":
		bridgeEvent.Type = msg.EventSystem
		bridgeEvent.System = &msg.SystemEvent{
			Subtype: "status",
			Message: e.Text,
		}

	case "error":
		bridgeEvent.Type = msg.EventError
		bridgeEvent.Error = &msg.ErrorEvent{Message: e.Text}

	default:
		bridgeEvent.Type = msg.EventSystem
		bridgeEvent.System = &msg.SystemEvent{
			Subtype: e.Kind,
			Message: e.Text,
		}
	}

	return bridgeEvent
}

// countSessionsByState counts sessions grouped by state.
func (g *Server) countSessionsByState() (running, idle, completed int) {
	g.sessions.Range(func(_, val any) bool {
		s := val.(*Session)
		s.mu.Lock()
		switch s.Status {
		case Running:
			running++
		case Idle:
			idle++
		case Completed:
			completed++
		}
		s.mu.Unlock()
		return true
	})
	return
}

// agentForSession answers which agent a session key belongs to, by asking the
// records that own that fact rather than by reading the key.
//
// A loaded session carries the agent it was built with; the sessions table
// carries the agent written when the session was created, and UpsertSession
// never overwrites it. A spawned child is why this exists: its key is its
// parent's key plus a suffix (sessionKeyForChild), so the key spells the
// parent's name while the child runs a different agent entirely. Reading the
// agent out of the key handed brigid's transcript to claxon.
//
// An empty name means no record of this key exists and the key itself cannot
// be read — the caller is naming a session that has never run, and every
// caller here reports that rather than routing to a default.
func (g *Server) agentForSession(key string) (string, error) {
	if val, ok := g.sessions.Load(key); ok {
		if name := val.(*Session).AgentName; name != "" {
			return name, nil
		}
	}
	if g.store != nil {
		name, err := g.store.SessionAgent(key)
		if err != nil {
			return "", err
		}
		if name != "" {
			return name, nil
		}
	}
	return agentFromTopLevelSessionKey(key), nil
}

// agentFromTopLevelSessionKey reads the agent name out of a top-level session
// key like "agent:NAME:main", and returns an empty name for anything else.
//
// It is the last resort behind agentForSession, for a key no record knows.
// A child key ("agent:NAME:main:sub:41287") carries its *parent's* name in that
// position and says nothing about the child's own agent, so this refuses to
// answer for one: an empty name becomes a visible error at the call site,
// where the parent's name would have become a silently wrong agent.
func agentFromTopLevelSessionKey(key string) string {
	if strings.Contains(key, ":sub:") {
		return ""
	}
	parts := strings.SplitN(key, ":", 3)
	if len(parts) >= 2 {
		return parts[1]
	}
	return ""
}

func timeOrNow(t *time.Time) time.Time {
	if t != nil {
		return *t
	}
	return time.Now()
}
