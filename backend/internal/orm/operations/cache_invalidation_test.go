package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/cache"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// newCachedEnv builds an environment carrying a memory cache manager and wraps
// it into the supplied context so ORM mutations can invalidate it.
func newCachedEnv(t *testing.T) (context.Context, *cache.Manager) {
	t.Helper()
	memory := cache.NewMemoryCache(5 * time.Minute)
	manager := cache.NewManager(memory, nil)

	envObj := env.New(context.Background(), nil, 1)
	envObj.SetCache(manager)

	return env.WithEnv(context.Background(), envObj), manager
}

func TestWriteInvalidatesCache(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	recomputeMgr := computed.NewRecomputeManager(pool)
	validator := constraint.NewValidator(pool)

	id := testutil.GetTestUserID(context.Background(), pool, t)
	ctx, manager := newCachedEnv(t)

	recordKey := recordCacheKey("res.users", id)
	if err := manager.Set(ctx, recordKey, "cached", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	if err := manager.Set(ctx, "res.users:list", "cached", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	if err := manager.Set(ctx, "res.users2:record:1", "keep", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	if err := Write(ctx, pool, reg, recomputeMgr, validator, "res.users", "res_users", []int64{id}, map[string]interface{}{"name": "Cache Invalidation"}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if _, found, _ := manager.Get(ctx, recordKey); found {
		t.Error("record key should be invalidated after write")
	}
	if _, found, _ := manager.Get(ctx, "res.users:list"); found {
		t.Error("model list key should be invalidated after write")
	}
	if _, found, _ := manager.Get(ctx, "res.users2:record:1"); !found {
		t.Error("unrelated model key should remain after write")
	}
}

func TestUnlinkInvalidatesCache(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	id := testutil.GetTestUserID(context.Background(), pool, t)
	ctx, manager := newCachedEnv(t)

	recordKey := recordCacheKey("res.users", id)
	if err := manager.Set(ctx, recordKey, "cached", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	if err := manager.Set(ctx, "res.users:list", "cached", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	if err := Unlink(ctx, pool, reg, nil, "res.users", "res_users", []int64{id}); err != nil {
		t.Fatalf("Unlink: %v", err)
	}

	if _, found, _ := manager.Get(ctx, recordKey); found {
		t.Error("record key should be invalidated after unlink")
	}
	if _, found, _ := manager.Get(ctx, "res.users:list"); found {
		t.Error("model list key should be invalidated after unlink")
	}
}

func TestCreateInvalidatesCache(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)
	ctx, manager := newCachedEnv(t)

	if err := manager.Set(ctx, "res.users:list", "cached", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}
	if err := manager.Set(ctx, "res.users2:list", "keep", 0); err != nil {
		t.Fatalf("seed cache: %v", err)
	}

	uniqueLogin := fmt.Sprintf("testuser_cache_%d", time.Now().UnixNano())
	values := map[string]interface{}{
		"name":     "Cache Test User",
		"login":    uniqueLogin,
		"email":    "cache@example.com",
		"password": "password123",
		"active":   true,
	}

	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", values)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, found, _ := manager.Get(ctx, "res.users:list"); found {
		t.Error("model list key should be invalidated after create")
	}
	if _, found, _ := manager.Get(ctx, "res.users2:list"); !found {
		t.Error("unrelated model key should remain after create")
	}

	// The newly-created record key must not be cached.
	if _, found, _ := manager.Get(ctx, recordCacheKey("res.users", id)); found {
		t.Error("newly created record key should not be cached")
	}
}
