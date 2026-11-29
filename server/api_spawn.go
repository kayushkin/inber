package server

import (
	"context"
	"encoding/json"
	"net/http"
)

// spawnContextOutlivingTheRequest is the context an HTTP handler hands to a
// spawn: the request's values, without its cancellation.
//
// A spawn answers "accepted" and does its work afterwards — the request row,
// the progress notice, the bus publish and then the wait for a subagent lane
// slot all run on a goroutine after the handler has returned. net/http cancels
// a request's context the moment ServeHTTP returns, so passing r.Context()
// meant every spawn accepted over HTTP waited for its lane with a context that
// was already dead: Queue.Enqueue refused about half of them while the lane had
// room and all of them once it was full, and the parent was told "enqueue
// failed: context canceled" (todo 656ff657).
//
// The request cannot be what owns the child, because its cancellation fires on
// every return, not when a client chooses to withdraw anything. Who may cancel
// a spawn — the parent session, a per-child stop — is a separate, open question;
// this only stops the HTTP exchange from answering it by accident. The deadline
// goes too: a request deadline bounds the exchange, and Spawn sets the child's
// own timeout.
func spawnContextOutlivingTheRequest(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}

// POST /api/spawn
func (g *Server) handleSpawn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SpawnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ParentKey == "" || req.Agent == "" || req.Task == "" {
		jsonError(w, "parent_key, agent, and task required", http.StatusBadRequest)
		return
	}

	resp, err := g.startChildSpawn(spawnContextOutlivingTheRequest(r), req)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonResponse(w, resp)
}

// POST /api/fork-spawn
func (g *Server) handleForkSpawn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ParentKey string         `json:"parent_key"`
		Tasks     []SpawnRequest `json:"tasks"`
		Model     string         `json:"model,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ParentKey == "" || len(req.Tasks) == 0 {
		jsonError(w, "parent_key and tasks required", http.StatusBadRequest)
		return
	}

	// Apply model override to all tasks.
	for i := range req.Tasks {
		if req.Model != "" && req.Tasks[i].Model == "" {
			req.Tasks[i].Model = req.Model
		}
	}

	responses, err := g.ForkAndSpawn(spawnContextOutlivingTheRequest(r), req.ParentKey, req.Tasks)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonResponse(w, responses)
}