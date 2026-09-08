package cache

import (
	"context"
	"testing"
	"time"
)

func TestMemoryCache_InvalidateExact(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("user:1", "u1", 0)
	cache.Set("user:10", "u10", 0)
	cache.Set("user:100", "u100", 0)

	cache.InvalidateExact("user:10")

	if _, ok := cache.Get("user:10"); ok {
		t.Error("user:10 should be invalidated")
	}
	if _, ok := cache.Get("user:1"); !ok {
		t.Error("user:1 should remain")
	}
	if _, ok := cache.Get("user:100"); !ok {
		t.Error("user:100 should remain")
	}
}

func TestMemoryCache_InvalidatePrefixDelimiterSafe(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("user", "namespace", 0)
	cache.Set("user:1", "u1", 0)
	cache.Set("user:1:name", "u1name", 0)
	cache.Set("user2", "u2", 0)
	cache.Set("username", "uname", 0)

	cache.InvalidatePrefix("user")

	if _, ok := cache.Get("user"); ok {
		t.Error("exact prefix key 'user' should be invalidated")
	}
	if _, ok := cache.Get("user:1"); ok {
		t.Error("user:1 should be invalidated")
	}
	if _, ok := cache.Get("user:1:name"); ok {
		t.Error("user:1:name should be invalidated")
	}
	if _, ok := cache.Get("user2"); !ok {
		t.Error("user2 should remain (delimiter-safe)")
	}
	if _, ok := cache.Get("username"); !ok {
		t.Error("username should remain (delimiter-safe)")
	}
}

func TestManager_InvalidateExactAndPrefix(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	manager.Set(ctx, "res.partner:record:1", "r1", 0)
	manager.Set(ctx, "res.partner:record:2", "r2", 0)
	manager.Set(ctx, "res.partner:list", "list", 0)
	manager.Set(ctx, "res.partner2:record:1", "other", 0)

	if err := manager.InvalidateExact(ctx, "res.partner:record:1"); err != nil {
		t.Fatalf("InvalidateExact: %v", err)
	}
	if _, found, _ := manager.Get(ctx, "res.partner:record:1"); found {
		t.Error("record:1 should be invalidated")
	}
	if _, found, _ := manager.Get(ctx, "res.partner:record:2"); !found {
		t.Error("record:2 should remain")
	}

	if err := manager.InvalidatePrefix(ctx, "res.partner"); err != nil {
		t.Fatalf("InvalidatePrefix: %v", err)
	}
	if _, found, _ := manager.Get(ctx, "res.partner:record:2"); found {
		t.Error("record:2 should be invalidated by prefix")
	}
	if _, found, _ := manager.Get(ctx, "res.partner:list"); found {
		t.Error("list should be invalidated by prefix")
	}
	if _, found, _ := manager.Get(ctx, "res.partner2:record:1"); !found {
		t.Error("res.partner2 should remain (delimiter-safe)")
	}
}

func TestManager_InvalidatePrefixEmpty(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	manager.Set(ctx, "key", "value", 0)

	if err := manager.InvalidatePrefix(ctx, ""); err != nil {
		t.Fatalf("InvalidatePrefix empty: %v", err)
	}
	if _, found, _ := manager.Get(ctx, "key"); !found {
		t.Error("empty prefix should not invalidate anything")
	}
}

func TestRedisCache_InvalidateExact_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	cache.Set(ctx, "test:invexact:1", "a", 0)
	cache.Set(ctx, "test:invexact:2", "b", 0)

	if err := cache.InvalidateExact(ctx, "test:invexact:1"); err != nil {
		t.Fatalf("InvalidateExact: %v", err)
	}

	if val, _ := cache.Get(ctx, "test:invexact:1"); val != nil {
		t.Error("test:invexact:1 should be deleted")
	}
	if val, _ := cache.Get(ctx, "test:invexact:2"); val != "b" {
		t.Error("test:invexact:2 should remain")
	}
}

func TestRedisCache_InvalidatePrefix_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	cache.Set(ctx, "test:invpref", "namespace", 0)
	cache.Set(ctx, "test:invpref:1", "a", 0)
	cache.Set(ctx, "test:invpref:1:name", "b", 0)
	cache.Set(ctx, "test:invpref2", "c", 0)

	if err := cache.InvalidatePrefix(ctx, "test:invpref"); err != nil {
		t.Fatalf("InvalidatePrefix: %v", err)
	}

	if val, _ := cache.Get(ctx, "test:invpref"); val != nil {
		t.Error("exact prefix key should be deleted")
	}
	if val, _ := cache.Get(ctx, "test:invpref:1"); val != nil {
		t.Error("test:invpref:1 should be deleted")
	}
	if val, _ := cache.Get(ctx, "test:invpref:1:name"); val != nil {
		t.Error("test:invpref:1:name should be deleted")
	}
	if val, _ := cache.Get(ctx, "test:invpref2"); val != "c" {
		t.Error("test:invpref2 should remain (delimiter-safe)")
	}
}
