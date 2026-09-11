package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// CreateDefaultsFunc fills in values a model derives from other records when
// the client did not supply them. It mirrors the part of Odoo's create-time
// precompute that runs before the INSERT, so a value it sets is written
// instead of the column default (or instead of a NOT NULL violation for a
// column the reference always populates).
type CreateDefaultsFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, values map[string]interface{}) error

var createDefaults = struct {
	mu    sync.RWMutex
	funcs map[string]CreateDefaultsFunc
}{funcs: map[string]CreateDefaultsFunc{}}

// RegisterCreateDefaults installs the create-time defaults function for a
// model, replacing any previous function. It is meant to be called from a
// module's init(), next to its model registration.
func RegisterCreateDefaults(model string, fn CreateDefaultsFunc) {
	createDefaults.mu.Lock()
	defer createDefaults.mu.Unlock()
	createDefaults.funcs[model] = fn
}

func applyCreateDefaults(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, values map[string]interface{}) error {
	createDefaults.mu.RLock()
	fn := createDefaults.funcs[model]
	createDefaults.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, dbPool, reg, values)
}
