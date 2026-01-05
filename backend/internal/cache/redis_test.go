package cache

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestNewRedisCache(t *testing.T) {
	// Test creating a RedisCache with nil client
	cache := NewRedisCache(nil, 5*time.Minute)

	if cache == nil {
		t.Error("expected non-nil cache")
	}
	if cache.defaultTTL != 5*time.Minute {
		t.Errorf("expected TTL 5m, got %v", cache.defaultTTL)
	}
}

func TestRedisCache_DefaultTTL(t *testing.T) {
	cache := NewRedisCache(nil, 10*time.Minute)

	if cache.defaultTTL != 10*time.Minute {
		t.Errorf("expected TTL 10m, got %v", cache.defaultTTL)
	}
}

func TestRedisCache_NilClientHandling(t *testing.T) {
	// RedisCache with nil client should be created successfully
	// Operations will fail at runtime when client methods are called
	cache := NewRedisCache(nil, 5*time.Minute)

	if cache.client != nil {
		t.Error("expected nil client")
	}
}

func TestRedisCache_ZeroTTL(t *testing.T) {
	// Test with zero TTL
	cache := NewRedisCache(nil, 0)

	if cache.defaultTTL != 0 {
		t.Errorf("expected TTL 0, got %v", cache.defaultTTL)
	}
}

func TestRedisCache_LargeTTL(t *testing.T) {
	// Test with large TTL
	largeTTL := 24 * 365 * time.Hour // 1 year
	cache := NewRedisCache(nil, largeTTL)

	if cache.defaultTTL != largeTTL {
		t.Errorf("expected TTL %v, got %v", largeTTL, cache.defaultTTL)
	}
}

// getTestRedisClient creates a Redis client for testing
func getTestRedisClient(t *testing.T) *redis.Client {
	t.Helper()

	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6380" // Default docker-compose redis port
	}

	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Logf("Redis not available at %s: %v", addr, err)
		return nil
	}

	// Clean up test keys on defer
	t.Cleanup(func() {
		// Delete all test keys
		keys, _ := client.Keys(ctx, "test:*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
		client.Close()
	})

	return client
}

func TestRedisCache_SetAndGet_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set a value
	err := cache.Set(ctx, "test:key1", "value1", 0)
	if err != nil {
		t.Fatalf("failed to set: %v", err)
	}

	// Get the value
	val, err := cache.Get(ctx, "test:key1")
	if err != nil {
		t.Fatalf("failed to get: %v", err)
	}
	if val != "value1" {
		t.Errorf("expected 'value1', got %v", val)
	}
}

func TestRedisCache_GetNonExistent_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Get non-existent key
	val, err := cache.Get(ctx, "test:nonexistent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != nil {
		t.Errorf("expected nil for non-existent key, got %v", val)
	}
}

func TestRedisCache_Delete_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set a value
	cache.Set(ctx, "test:key1", "value1", 0)

	// Delete it
	err := cache.Delete(ctx, "test:key1")
	if err != nil {
		t.Fatalf("failed to delete: %v", err)
	}

	// Verify deleted
	val, err := cache.Get(ctx, "test:key1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != nil {
		t.Error("expected key to be deleted")
	}
}

func TestRedisCache_SetWithCustomTTL_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set with short TTL
	err := cache.Set(ctx, "test:ttl_key", "value", 100*time.Millisecond)
	if err != nil {
		t.Fatalf("failed to set: %v", err)
	}

	// Verify it exists
	val, err := cache.Get(ctx, "test:ttl_key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "value" {
		t.Error("expected value to exist")
	}

	// Wait for TTL
	time.Sleep(150 * time.Millisecond)

	// Should be expired
	val, err = cache.Get(ctx, "test:ttl_key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != nil {
		t.Error("expected key to be expired")
	}
}

func TestRedisCache_SetJSON_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set a map value (will be JSON serialized)
	data := map[string]interface{}{
		"name": "test",
		"age":  42,
	}
	err := cache.Set(ctx, "test:json_key", data, 0)
	if err != nil {
		t.Fatalf("failed to set: %v", err)
	}

	// Get the value
	val, err := cache.Get(ctx, "test:json_key")
	if err != nil {
		t.Fatalf("failed to get: %v", err)
	}

	// Value should be deserialized as map
	m, ok := val.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map, got %T", val)
	}
	if m["name"] != "test" {
		t.Errorf("expected name 'test', got %v", m["name"])
	}
}

func TestRedisCache_Stats_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	// Stats should contain info
	if _, ok := stats["info"]; !ok {
		t.Error("expected 'info' in stats")
	}
}

func TestRedisCache_Invalidate_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set multiple keys
	cache.Set(ctx, "test:user:1", "user1", 0)
	cache.Set(ctx, "test:user:2", "user2", 0)
	cache.Set(ctx, "test:product:1", "product1", 0)

	// Invalidate user keys
	err := cache.Invalidate(ctx, "test:user:*")
	if err != nil {
		t.Fatalf("failed to invalidate: %v", err)
	}

	// User keys should be gone
	val1, _ := cache.Get(ctx, "test:user:1")
	val2, _ := cache.Get(ctx, "test:user:2")
	if val1 != nil || val2 != nil {
		t.Error("expected user keys to be invalidated")
	}

	// Product key should remain
	val3, _ := cache.Get(ctx, "test:product:1")
	if val3 != "product1" {
		t.Error("expected product key to remain")
	}
}

func TestRedisCache_Clear_WithRedis(t *testing.T) {
	client := getTestRedisClient(t)
	if client == nil {
		t.Skip("Skipping Redis test - Redis not available")
	}

	// Use a fresh client with a test database
	cache := NewRedisCache(client, 5*time.Minute)
	ctx := context.Background()

	// Set some keys
	cache.Set(ctx, "test:clear:1", "value1", 0)
	cache.Set(ctx, "test:clear:2", "value2", 0)

	// Clear is a dangerous operation - skip in tests that share Redis
	// Just verify the function signature works
	t.Log("Clear operation not tested to avoid affecting other tests")
}
