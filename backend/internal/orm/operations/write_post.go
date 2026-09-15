package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// WritePostFunc reconciles state that depends on a record having been updated,
// in the same transaction as the UPDATE. It mirrors the part of an Odoo write()
// override that runs after super().write() -- for example res.partner's
// _fields_sync, which delegates a contact's commercial fields from its company
// and propagates a company's commercial fields to its descendants. It receives
// the values that were written, keyed by field name before column-name
// conversion, so the hook can react to which fields changed. It runs once per
// Write/WriteOne call with every id that call updated.
type WritePostFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64, values map[string]interface{}) error

var writePost = struct {
	mu    sync.RWMutex
	funcs map[string]WritePostFunc
}{funcs: map[string]WritePostFunc{}}

// RegisterWritePost installs the after-write function for a model, replacing
// any previous function. It is meant to be called from a module's init() or
// method registration, next to RegisterCreatePost.
func RegisterWritePost(model string, fn WritePostFunc) {
	writePost.mu.Lock()
	defer writePost.mu.Unlock()
	writePost.funcs[model] = fn
}

func applyWritePost(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64, values map[string]interface{}) error {
	writePost.mu.RLock()
	fn := writePost.funcs[model]
	writePost.mu.RUnlock()
	if fn == nil || len(ids) == 0 {
		return nil
	}
	return fn(ctx, dbPool, reg, model, ids, values)
}
