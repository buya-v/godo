package operations

import (
	"context"
	"sync"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// CreatePostFunc reconciles state that depends on a record existing, in the
// same transaction as the INSERT. It mirrors the part of Odoo's create()
// override that runs after super().create() -- for example mail.thread.create
// subscribing the creating user's partner as a follower. It runs once per
// Create/CreateBatch call with every id that call inserted, in insertion
// order.
type CreatePostFunc func(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64) error

var createPost = struct {
	mu    sync.RWMutex
	funcs map[string]CreatePostFunc
}{funcs: map[string]CreatePostFunc{}}

// RegisterCreatePost installs the after-create function for a model,
// replacing any previous function. It is meant to be called from a module's
// init() or method registration, next to RegisterCreateDefaults.
func RegisterCreatePost(model string, fn CreatePostFunc) {
	createPost.mu.Lock()
	defer createPost.mu.Unlock()
	createPost.funcs[model] = fn
}

func applyCreatePost(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, ids []int64) error {
	createPost.mu.RLock()
	fn := createPost.funcs[model]
	createPost.mu.RUnlock()
	if fn == nil || len(ids) == 0 {
		return nil
	}
	return fn(ctx, dbPool, reg, model, ids)
}
