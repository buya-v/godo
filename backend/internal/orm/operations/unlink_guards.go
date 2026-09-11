package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// UnlinkGuardFunc refuses an unlink when a model's own rules forbid deleting
// the records in their current state. It mirrors the part of Odoo's unlink
// override that raises before super().unlink(): a sale.order that has been
// sent or confirmed cannot be deleted until it is cancelled. It returns nil to
// allow the delete, or a classified error (typically *ClassifiedError naming
// the reference's exception class) to refuse it.
type UnlinkGuardFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64) error

var unlinkGuards = struct {
	mu    sync.RWMutex
	funcs map[string]UnlinkGuardFunc
}{funcs: map[string]UnlinkGuardFunc{}}

// RegisterUnlinkGuard installs the unlink guard for a model, replacing any
// previous guard. It is meant to be called from a module's init(), next to its
// model registration.
func RegisterUnlinkGuard(model string, fn UnlinkGuardFunc) {
	unlinkGuards.mu.Lock()
	defer unlinkGuards.mu.Unlock()
	unlinkGuards.funcs[model] = fn
}

func applyUnlinkGuard(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64) error {
	unlinkGuards.mu.RLock()
	fn := unlinkGuards.funcs[model]
	unlinkGuards.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, dbPool, reg, ids)
}
