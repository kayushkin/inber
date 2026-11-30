// Package agentstoreaccess is how inber reads and writes agent-store: either
// the SQLite file directly (today's way, and the default), or llm-bridge-server's
// agent-store routes, once the bridge has taken agent-store in and the file
// stops being written.
//
// What inber reads from agent-store, either way:
//   - every agent registered with the inber harness, with its nature, tools and
//     limits (tables agents, harness, agent_harness, agent_nature,
//     agent_harness_tools; bridge route GET /configs?harness=inber);
//   - agents' statuses (agent_status joined to agents; GET /agents);
//   - each agent and its harness rows (agents, agent_harness; GET /agents and
//     GET /agents/{slug}/harnesses).
//
// And the one thing it writes: an agent's inber harness row, from
// PATCH /api/agents/config (agent_harness; POST /agents/{slug}/harnesses).
package agentstoreaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	agentstore "github.com/kayushkin/agent-store"
	"github.com/kayushkin/inber/internal/llmbridgeclient"
)

// ErrAgentNotFound is the error, wrapped, for a slug agent-store does not hold.
var ErrAgentNotFound = errors.New("agent not found in agent-store")

// Store is what inber does with agent-store.
type Store interface {
	// AllAgentConfigs is every agent registered with harnessID, and the
	// harness's default agent's slug ("" when it has none).
	AllAgentConfigs(harnessID string) ([]agentstore.FullAgentConfig, string, error)
	// ListStatuses is every recorded agent status.
	ListStatuses() ([]agentstore.AgentStatus, error)
	// GetStatus is the recorded statuses of one agent; an unknown slug is an error.
	GetStatus(agentSlug string) ([]agentstore.AgentStatus, error)
	// ListAgents is every agent, ordered by slug.
	ListAgents() ([]agentstore.Agent, error)
	// AgentHarnesses is one agent's harness rows; an unknown slug is
	// ErrAgentNotFound.
	AgentHarnesses(agentSlug string) ([]agentstore.AgentHarness, error)
	// UpsertAgentHarness writes one of the agent's harness rows; an unknown
	// slug is ErrAgentNotFound.
	UpsertAgentHarness(agentSlug string, harness agentstore.AgentHarness) error
	Close() error
}

// Location says where agent-store is: the bridge when Bridge is set, and
// otherwise the SQLite file at DatabasePath ("" = agent-store's default,
// ~/.config/agent-store/agents.db). Setting both is a mistake Open refuses.
type Location struct {
	DatabasePath string
	Bridge       *llmbridgeclient.Client
}

// String names the location for logs.
func (l Location) String() string {
	if l.Bridge != nil {
		return "llm-bridge " + l.Bridge.BaseURL()
	}
	if l.DatabasePath == "" {
		return agentstore.DefaultPath()
	}
	return l.DatabasePath
}

// Open opens agent-store where l says. The file is opened now; the bridge is
// asked for its agent list once, so an unreachable bridge or a refused token
// fails here, as an unreadable file does.
func (l Location) Open() (Store, error) {
	if l.Bridge != nil {
		if l.DatabasePath != "" {
			return nil, fmt.Errorf("agent-store: both a database path (%s) and llm-bridge (%s) are set; set one", l.DatabasePath, l.Bridge.BaseURL())
		}
		store := &bridgeStore{client: l.Bridge}
		if _, err := store.ListAgents(); err != nil {
			return nil, fmt.Errorf("agent-store through llm-bridge: %w", err)
		}
		return store, nil
	}
	path := l.DatabasePath
	if path == "" {
		path = agentstore.DefaultPath()
	}
	opened, err := agentstore.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open agent-store at %s: %w", path, err)
	}
	return FromDatabase(opened), nil
}

// FromDatabase wraps an agent-store database already open.
func FromDatabase(store *agentstore.Store) Store {
	return databaseStore{store: store}
}

// databaseStore reads and writes agents.db directly.
type databaseStore struct {
	store *agentstore.Store
}

func (d databaseStore) AllAgentConfigs(harnessID string) ([]agentstore.FullAgentConfig, string, error) {
	return d.store.GetAllAgentConfigs(harnessID)
}

func (d databaseStore) ListStatuses() ([]agentstore.AgentStatus, error) {
	return d.store.ListStatuses()
}

func (d databaseStore) GetStatus(agentSlug string) ([]agentstore.AgentStatus, error) {
	return d.store.GetStatus(agentSlug)
}

func (d databaseStore) ListAgents() ([]agentstore.Agent, error) {
	return d.store.ListAgents()
}

func (d databaseStore) agentBySlug(agentSlug string) (*agentstore.Agent, error) {
	agent, err := d.store.GetAgentBySlug(agentSlug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: %q", ErrAgentNotFound, agentSlug)
	}
	if err != nil {
		return nil, fmt.Errorf("agent %q: %w", agentSlug, err)
	}
	return agent, nil
}

func (d databaseStore) AgentHarnesses(agentSlug string) ([]agentstore.AgentHarness, error) {
	agent, err := d.agentBySlug(agentSlug)
	if err != nil {
		return nil, err
	}
	return d.store.GetAgentHarnesses(agent.ID)
}

func (d databaseStore) UpsertAgentHarness(agentSlug string, harness agentstore.AgentHarness) error {
	agent, err := d.agentBySlug(agentSlug)
	if err != nil {
		return err
	}
	harness.AgentID = agent.ID
	return d.store.UpsertAgentHarness(&harness)
}

func (d databaseStore) Close() error { return d.store.Close() }

// bridgeStore calls llm-bridge-server's agent-store routes.
type bridgeStore struct {
	client *llmbridgeclient.Client
}

// bridgeAgent is one row of the bridge's GET /agents: the agent, and the
// status it reports for it.
type bridgeAgent struct {
	agentstore.Agent
	Status          string  `json:"status"`
	StatusTask      *string `json:"status_task,omitempty"`
	StatusSessionID *string `json:"status_session_id,omitempty"`
	StatusSince     *int64  `json:"status_since,omitempty"`
}

func (b *bridgeStore) AllAgentConfigs(harnessID string) ([]agentstore.FullAgentConfig, string, error) {
	var answer struct {
		Default string                       `json:"default"`
		Agents  []agentstore.FullAgentConfig `json:"agents"`
	}
	if err := b.client.GetJSON(context.Background(), "/configs", url.Values{"harness": {harnessID}}, &answer); err != nil {
		return nil, "", err
	}
	return answer.Agents, answer.Default, nil
}

func (b *bridgeStore) listAgentsWithStatus() ([]bridgeAgent, error) {
	var agents []bridgeAgent
	if err := b.client.GetJSON(context.Background(), "/agents", nil, &agents); err != nil {
		return nil, err
	}
	return agents, nil
}

// ListStatuses answers from GET /agents. The bridge reports one status per
// agent rather than one per harness, names no harness, and says "idle" for an
// agent with no status recorded. So an agent counts as having a status only
// when the bridge reports something beyond a bare "idle".
func (b *bridgeStore) ListStatuses() ([]agentstore.AgentStatus, error) {
	agents, err := b.listAgentsWithStatus()
	if err != nil {
		return nil, err
	}
	var statuses []agentstore.AgentStatus
	for _, agent := range agents {
		if status, recorded := statusOf(agent); recorded {
			statuses = append(statuses, status)
		}
	}
	return statuses, nil
}

func (b *bridgeStore) GetStatus(agentSlug string) ([]agentstore.AgentStatus, error) {
	agents, err := b.listAgentsWithStatus()
	if err != nil {
		return nil, err
	}
	for _, agent := range agents {
		if agent.Slug != agentSlug {
			continue
		}
		if status, recorded := statusOf(agent); recorded {
			return []agentstore.AgentStatus{status}, nil
		}
		return nil, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrAgentNotFound, agentSlug)
}

func statusOf(agent bridgeAgent) (agentstore.AgentStatus, bool) {
	recorded := agent.Status != "idle" || agent.StatusTask != nil || agent.StatusSessionID != nil || agent.StatusSince != nil
	return agentstore.AgentStatus{
		AgentSlug:   agent.Slug,
		DisplayName: agent.DisplayName,
		Emoji:       agent.Emoji,
		Status:      agent.Status,
		Task:        agent.StatusTask,
		SessionID:   agent.StatusSessionID,
		StartedAt:   agent.StatusSince,
	}, recorded
}

func (b *bridgeStore) ListAgents() ([]agentstore.Agent, error) {
	agents, err := b.listAgentsWithStatus()
	if err != nil {
		return nil, err
	}
	out := make([]agentstore.Agent, len(agents))
	for i, agent := range agents {
		out[i] = agent.Agent
	}
	return out, nil
}

func (b *bridgeStore) AgentHarnesses(agentSlug string) ([]agentstore.AgentHarness, error) {
	var harnesses []agentstore.AgentHarness
	err := b.client.GetJSON(context.Background(), "/agents/"+url.PathEscape(agentSlug)+"/harnesses", nil, &harnesses)
	if err != nil {
		return nil, notFoundAsErrAgentNotFound(agentSlug, err)
	}
	return harnesses, nil
}

func (b *bridgeStore) UpsertAgentHarness(agentSlug string, harness agentstore.AgentHarness) error {
	err := b.client.PostJSON(context.Background(), "/agents/"+url.PathEscape(agentSlug)+"/harnesses", harness, nil)
	return notFoundAsErrAgentNotFound(agentSlug, err)
}

// notFoundAsErrAgentNotFound turns the bridge's 404 for an agent route, which
// it gives only for an unknown slug, into ErrAgentNotFound.
func notFoundAsErrAgentNotFound(agentSlug string, err error) error {
	var refused *llmbridgeclient.ResponseError
	if errors.As(err, &refused) && refused.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %q (%v)", ErrAgentNotFound, agentSlug, err)
	}
	return err
}

func (b *bridgeStore) Close() error { return nil }
