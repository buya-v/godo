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

// UnlinkPreDeleteFunc captures whatever a model's post-delete step needs from
// the records about to be deleted. It runs immediately before the DELETE, in
// the same transaction. The value it returns is handed back to the matching
// UnlinkPostDeleteFunc.
type UnlinkPreDeleteFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64) (interface{}, error)

// UnlinkPostDeleteFunc reconciles state the DELETE invalidated. It runs after
// the rows -- and every row cascaded away by their foreign keys -- are gone,
// in the same transaction. preDelete is whatever the model's
// UnlinkPreDeleteFunc returned, so a step can act on records whose only link
// to the deleted row was removed by ON DELETE CASCADE.
type UnlinkPostDeleteFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64, preDelete interface{}) error

type unlinkPostDeleteHook struct {
	preDelete  UnlinkPreDeleteFunc
	postDelete UnlinkPostDeleteFunc
}

var unlinkPostDeleteHooks = struct {
	mu    sync.RWMutex
	hooks map[string]unlinkPostDeleteHook
}{hooks: map[string]unlinkPostDeleteHook{}}

// RegisterUnlinkPostDelete installs the post-delete step for a model,
// replacing any previous one. preDelete may be nil; when set it runs before
// the DELETE so the step can capture the records a cascade is about to
// unlink. postDelete is required: passing nil removes any registered step.
// It follows the same lifecycle as RegisterUnlinkGuard -- called from the
// module that owns the model.
func RegisterUnlinkPostDelete(model string, preDelete UnlinkPreDeleteFunc, postDelete UnlinkPostDeleteFunc) {
	unlinkPostDeleteHooks.mu.Lock()
	defer unlinkPostDeleteHooks.mu.Unlock()
	if postDelete == nil {
		delete(unlinkPostDeleteHooks.hooks, model)
		return
	}
	unlinkPostDeleteHooks.hooks[model] = unlinkPostDeleteHook{preDelete: preDelete, postDelete: postDelete}
}

func unlinkPostDeleteHookFor(model string) (unlinkPostDeleteHook, bool) {
	unlinkPostDeleteHooks.mu.RLock()
	defer unlinkPostDeleteHooks.mu.RUnlock()
	hook, ok := unlinkPostDeleteHooks.hooks[model]
	return hook, ok
}
