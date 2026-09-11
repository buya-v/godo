package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
)

// ModelDefaultsFunc contributes the values a model's _default_* methods supply
// to a default_get or an onchange first_call, for the fields the caller asked
// about. Unlike CreateDefaultsFunc it never receives caller data -- there is
// none to preserve -- and may depend on the request environment (env.company)
// or a database lookup for a stand-in.
type ModelDefaultsFunc func(ctx context.Context, dbPool *db.Pool, requested []string) map[string]interface{}

var modelDefaults = struct {
	mu    sync.RWMutex
	funcs map[string]ModelDefaultsFunc
}{funcs: map[string]ModelDefaultsFunc{}}

// RegisterModelDefaults installs the default-value hook for a model. It is the
// read-side complement of RegisterCreateDefaults: RegisterCreateDefaults fills
// values a create would otherwise omit, this fills values a form shows before
// the user sets them.
func RegisterModelDefaults(model string, fn ModelDefaultsFunc) {
	modelDefaults.mu.Lock()
	defer modelDefaults.mu.Unlock()
	modelDefaults.funcs[model] = fn
}

// ModelDefaultValues returns the defaults the model declares for requested
// fields, or nil when the model registers none.
func ModelDefaultValues(ctx context.Context, dbPool *db.Pool, model string, requested []string) map[string]interface{} {
	modelDefaults.mu.RLock()
	fn := modelDefaults.funcs[model]
	modelDefaults.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, dbPool, requested)
}

// CurrentCompanyID returns the company a default should use: the request
// environment's company when one is set, else godo's single company (lowest
// id). It is the env.company stand-in crm_methods and the onchange first_call
// already use.
func CurrentCompanyID(ctx context.Context, dbPool *db.Pool) int64 {
	if environment, ok := env.FromContext(ctx); ok {
		if companyID := environment.Company(); companyID > 0 {
			return companyID
		}
	}
	if dbPool == nil {
		return 0
	}
	var companyID int64
	if err := dbPool.QueryRow(ctx, `SELECT id FROM res_company ORDER BY id LIMIT 1`).Scan(&companyID); err != nil {
		return 0
	}
	return companyID
}
