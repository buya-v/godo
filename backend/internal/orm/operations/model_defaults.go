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

// ModelContextDefaultsFunc is ModelDefaultsFunc with the caller's execute_kw
// kwargs. It exists for the models whose _default_* methods read the request
// context -- account.payment.register defaults its payment_date from
// active_model/active_ids, exactly as the reference's
// _default_payment_date does.
type ModelContextDefaultsFunc func(ctx context.Context, dbPool *db.Pool, requested []string, kwargs map[string]interface{}) map[string]interface{}

var modelContextDefaults = struct {
	mu    sync.RWMutex
	funcs map[string]ModelContextDefaultsFunc
}{funcs: map[string]ModelContextDefaultsFunc{}}

// RegisterModelContextDefaults installs the context-aware default hook for a
// model. It runs after ModelDefaultValues and only fills values those did not.
func RegisterModelContextDefaults(model string, fn ModelContextDefaultsFunc) {
	modelContextDefaults.mu.Lock()
	defer modelContextDefaults.mu.Unlock()
	modelContextDefaults.funcs[model] = fn
}

// ModelContextDefaultValues returns the context-aware defaults the model
// declares for requested fields, or nil when the model registers none.
func ModelContextDefaultValues(ctx context.Context, dbPool *db.Pool, model string, requested []string, kwargs map[string]interface{}) map[string]interface{} {
	modelContextDefaults.mu.RLock()
	fn := modelContextDefaults.funcs[model]
	modelContextDefaults.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, dbPool, requested, kwargs)
}

// ContextActiveModel returns the execute_kw context's active_model, or "" when
// the request carries none.
func ContextActiveModel(kwargs map[string]interface{}) string {
	context, _ := kwargs["context"].(map[string]interface{})
	model, _ := context["active_model"].(string)
	return model
}

// ContextActiveIDs returns the execute_kw context's active_ids as int64s. The
// value can arrive as a JSON array of numbers, floats or (REST) strings; any
// shape that is not a list yields nil.
func ContextActiveIDs(kwargs map[string]interface{}) []int64 {
	context, _ := kwargs["context"].(map[string]interface{})
	raw, ok := context["active_ids"].([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(raw))
	for _, value := range raw {
		switch typed := value.(type) {
		case int64:
			ids = append(ids, typed)
		case int:
			ids = append(ids, int64(typed))
		case float64:
			ids = append(ids, int64(typed))
		}
	}
	return ids
}

// CurrentCompanyID returns the company a default should use: the request
// environment's company when one is set, else godo's single company (lowest
// id). It is the env.company stand-in crm_methods and the onchange first_call
// already use.
func CurrentOrganisationID(ctx context.Context, dbPool *db.Pool) int64 {
	if environment, ok := env.FromContext(ctx); ok {
		if companyID := environment.Organisation(); companyID > 0 {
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
