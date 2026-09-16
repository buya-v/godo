package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// WriteGuardFunc refuses a write when a model's own write override raises
// before super().write(). It mirrors that part of an Odoo `write` override: the
// sale.order.line guard that refuses protected fields when the line's order is
// locked. It returns nil to allow the write, or a classified error (typically
// *ClassifiedError naming the reference's exception class) to refuse it.
type WriteGuardFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64, values map[string]interface{}) error

var writeGuards = struct {
	mu    sync.RWMutex
	funcs map[string]WriteGuardFunc
}{funcs: map[string]WriteGuardFunc{}}

// RegisterWriteGuard installs the write guard for a model, replacing any
// previous guard. It is meant to be called from a module's init(), next to its
// model registration.
func RegisterWriteGuard(model string, fn WriteGuardFunc) {
	writeGuards.mu.Lock()
	defer writeGuards.mu.Unlock()
	writeGuards.funcs[model] = fn
}

func applyWriteGuard(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64, values map[string]interface{}) error {
	writeGuards.mu.RLock()
	fn := writeGuards.funcs[model]
	writeGuards.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, dbPool, reg, ids, values)
}
