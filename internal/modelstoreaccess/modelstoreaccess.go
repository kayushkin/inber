// Package modelstoreaccess is how inber reads model-store: either the SQLite
// file directly (today's way, and the default), or llm-bridge-server's
// model-store routes, once the bridge has taken model-store in and the file
// stops being written.
//
// What inber reads from model-store, either way: a model by id, alias or role,
// for its provider, context window and prices (tables models, model_aliases,
// model_roles; bridge routes GET /models/api/models and
// GET /models/api/roles/{role}); every model with its health, for inber's own
// GET /api/models (models, model_aliases, model_health; GET /models/api/models);
// and, for failover, each model's health and the enabled models by priority
// (model_health, models).
//
// What it writes, only to the file: each model call's outcome
// (RecordSuccess/RecordError, table model_health). The bridge has no route
// that records an outcome, so through the bridge inber records none, and reads
// no health for failover either: health that nothing updates would keep a
// model marked down forever. See bridgeCatalog.GetHealth.
package modelstoreaccess

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/kayushkin/inber/internal/llmbridgeclient"
	modelstore "github.com/kayushkin/model-store"
)

// Catalog is what inber does with model-store. *modelstore.Store is one.
type Catalog interface {
	ResolveModel(idOrAliasOrRole string) (*modelstore.Model, error)
	GetHealth(model string) *modelstore.ModelHealth
	FailoverChain() ([]modelstore.Model, error)
	RecordSuccess(model string, durationMs int64)
	RecordError(model string, errMsg string)
	AllModelsWithStatus() ([]modelstore.ModelStatus, error)
	Close() error
}

var _ Catalog = (*modelstore.Store)(nil)

// Location says where model-store is: the bridge when Bridge is set, and
// otherwise model-store's own SQLite file (~/.config/model-store/store.db).
type Location struct {
	Bridge *llmbridgeclient.Client
}

// String names the location for logs.
func (l Location) String() string {
	if l.Bridge != nil {
		return "llm-bridge " + l.Bridge.BaseURL()
	}
	return modelstore.DefaultPath()
}

// Open opens model-store where l says. It returns a nil Catalog, never a nil
// *modelstore.Store inside one, when it fails. The bridge is asked for its
// model list once, so an unreachable bridge or a refused token fails here.
func (l Location) Open() (Catalog, error) {
	if l.Bridge != nil {
		catalog := NewBridgeCatalog(l.Bridge)
		if _, err := catalog.models(); err != nil {
			return nil, fmt.Errorf("model-store through llm-bridge: %w", err)
		}
		return catalog, nil
	}
	store, err := modelstore.Open("")
	if err != nil {
		return nil, err
	}
	return store, nil
}

// modelListLifetime is how long the bridge catalog reuses one model list. Cost
// is worked out for every turn and for every line of a replayed session log,
// so asking the bridge each time would be a call per line; a minute-old price
// or alias is the cost of not doing that.
const modelListLifetime = 30 * time.Second

// BridgeCatalog reads model-store through llm-bridge-server.
type BridgeCatalog struct {
	client *llmbridgeclient.Client
	now    func() time.Time

	mu        sync.Mutex
	list      []modelstore.ModelStatus
	fetchedAt time.Time
}

// NewBridgeCatalog returns a catalog that asks the bridge behind client.
func NewBridgeCatalog(client *llmbridgeclient.Client) *BridgeCatalog {
	return &BridgeCatalog{client: client, now: time.Now}
}

func (b *BridgeCatalog) fetchModels() ([]modelstore.ModelStatus, error) {
	var list []modelstore.ModelStatus
	if err := b.client.GetJSON(context.Background(), "/models/api/models", nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// models is the bridge's model list, at most modelListLifetime old.
func (b *BridgeCatalog) models() ([]modelstore.ModelStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.list != nil && b.now().Sub(b.fetchedAt) < modelListLifetime {
		return b.list, nil
	}
	list, err := b.fetchModels()
	if err != nil {
		return nil, err
	}
	b.list, b.fetchedAt = list, b.now()
	return list, nil
}

// ResolveModel finds a model the way model-store's ResolveModel does: by id,
// then by alias, then as a role, which the bridge resolves.
func (b *BridgeCatalog) ResolveModel(idOrAliasOrRole string) (*modelstore.Model, error) {
	list, err := b.models()
	if err != nil {
		return nil, err
	}
	for _, status := range list {
		if status.ID == idOrAliasOrRole {
			model := status.Model
			return &model, nil
		}
	}
	for _, status := range list {
		for _, alias := range status.Aliases {
			if alias == idOrAliasOrRole {
				model := status.Model
				return &model, nil
			}
		}
	}
	var model modelstore.Model
	err = b.client.GetJSON(context.Background(), "/models/api/roles/"+url.PathEscape(idOrAliasOrRole), nil, &model)
	var refused *llmbridgeclient.ResponseError
	if errors.As(err, &refused) && refused.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("model not found: %s (%s)", idOrAliasOrRole, refused.Body)
	}
	if err != nil {
		return nil, err
	}
	return &model, nil
}

// GetHealth reports every model as never tried. The bridge records no model
// outcomes, so the health it holds is whatever was imported and never
// changes; failing over on it would keep a model that was down at the
// import marked down for good. With every model unknown, inber uses the
// model it was asked for.
func (b *BridgeCatalog) GetHealth(model string) *modelstore.ModelHealth {
	return &modelstore.ModelHealth{Model: model}
}

// FailoverChain is the enabled models, by priority.
func (b *BridgeCatalog) FailoverChain() ([]modelstore.Model, error) {
	list, err := b.models()
	if err != nil {
		return nil, err
	}
	var chain []modelstore.Model
	for _, status := range list {
		if status.Enabled {
			chain = append(chain, status.Model)
		}
	}
	sort.SliceStable(chain, func(i, j int) bool { return chain[i].Priority < chain[j].Priority })
	return chain, nil
}

// RecordSuccess records nothing: the bridge has no route for it. It says so.
func (b *BridgeCatalog) RecordSuccess(model string, durationMs int64) {
	log.Printf("[models] not recording a success for %s (%d ms): llm-bridge has no route for model outcomes", model, durationMs)
}

// RecordError records nothing: the bridge has no route for it. It says so.
func (b *BridgeCatalog) RecordError(model string, errMsg string) {
	log.Printf("[models] not recording an error for %s (%q): llm-bridge has no route for model outcomes", model, errMsg)
}

// AllModelsWithStatus is the bridge's model list as it answers now.
func (b *BridgeCatalog) AllModelsWithStatus() ([]modelstore.ModelStatus, error) {
	return b.fetchModels()
}

// Close does nothing; the catalog holds no connection.
func (b *BridgeCatalog) Close() error { return nil }
