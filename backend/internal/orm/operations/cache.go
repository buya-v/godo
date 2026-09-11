package operations

import (
	"context"
	"strconv"

	"github.com/buya-v/godo/internal/cache"
	"github.com/buya-v/godo/internal/orm/env"
)

// cacheKeyDelimiter is shared with the cache package's delimiter-safe prefix
// invalidation. Record keys are namespaced as "<model>:record:<id>"; the model
// name alone namespaces all model-wide entries (list/search results).
const cacheKeyDelimiter = ":"

func recordCacheKey(model string, id int64) string {
	return model + cacheKeyDelimiter + "record" + cacheKeyDelimiter + strconv.FormatInt(id, 10)
}

// invalidateCache evicts the model namespace and the affected record keys after
// a successful mutation. It is a no-op when the environment carries no cache.
func invalidateCache(ctx context.Context, model string, ids []int64) {
	if model == "" {
		return
	}
	// Inside a unit of work the eviction and the security reload wait for the
	// commit; see AfterCommit.
	evicted := append([]int64(nil), ids...)
	afterCommit(ctx, func(ctx context.Context) { evictCaches(ctx, model, evicted) })
}

func evictCaches(ctx context.Context, model string, ids []int64) {

	// The security service caches record rules and access rights in memory and
	// reloads them only at startup, so a write to one of those models has to
	// tell it to re-read. Done here rather than at each call site so that every
	// path which already invalidates the record cache invalidates this too.
	invalidateSecurityCache(ctx, model)

	envObj, ok := env.FromContext(ctx)
	if !ok || envObj == nil {
		return
	}

	cm, ok := envObj.Cache().(*cache.Manager)
	if !ok || cm == nil {
		return
	}

	_ = cm.InvalidatePrefix(ctx, model)
	for _, id := range ids {
		_ = cm.InvalidateExact(ctx, recordCacheKey(model, id))
	}
}
