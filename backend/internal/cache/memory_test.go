package cache

import (
	"testing"
	"time"
)

func TestNewMemoryCache(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	if cache == nil {
		t.Error("expected non-nil cache")
	}
	if cache.data == nil {
		t.Error("expected data map to be initialized")
	}
	if cache.defaultTTL != 5*time.Minute {
		t.Errorf("expected TTL 5m, got %v", cache.defaultTTL)
	}
}

func TestMemoryCache_SetAndGet(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)

	val, ok := cache.Get("key1")
	if !ok {
		t.Error("expected key to be found")
	}
	if val != "value1" {
		t.Errorf("expected value1, got %v", val)
	}
}

func TestMemoryCache_GetNonExistent(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	val, ok := cache.Get("nonexistent")
	if ok {
		t.Error("expected key not to be found")
	}
	if val != nil {
		t.Errorf("expected nil value, got %v", val)
	}
}

func TestMemoryCache_SetWithCustomTTL(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 100*time.Millisecond)

	// Should be found immediately
	val, ok := cache.Get("key1")
	if !ok || val != "value1" {
		t.Error("expected to find key immediately after set")
	}

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Should be expired now
	val, ok = cache.Get("key1")
	if ok {
		t.Error("expected key to be expired")
	}
}

func TestMemoryCache_Delete(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)
	cache.Delete("key1")

	val, ok := cache.Get("key1")
	if ok {
		t.Error("expected key to be deleted")
	}
	if val != nil {
		t.Errorf("expected nil value, got %v", val)
	}
}

func TestMemoryCache_Clear(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)
	cache.Set("key2", "value2", 0)
	cache.Set("key3", "value3", 0)

	cache.Clear()

	_, ok1 := cache.Get("key1")
	_, ok2 := cache.Get("key2")
	_, ok3 := cache.Get("key3")

	if ok1 || ok2 || ok3 {
		t.Error("expected all keys to be cleared")
	}
}

func TestMemoryCache_Invalidate(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("user:1", "user1", 0)
	cache.Set("user:2", "user2", 0)
	cache.Set("product:1", "product1", 0)

	// Invalidate all user keys
	cache.Invalidate("user:")

	_, ok1 := cache.Get("user:1")
	_, ok2 := cache.Get("user:2")
	_, ok3 := cache.Get("product:1")

	if ok1 || ok2 {
		t.Error("expected user keys to be invalidated")
	}
	if !ok3 {
		t.Error("expected product key to remain")
	}
}

func TestMemoryCache_Stats(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)
	cache.Set("key2", "value2", 0)

	stats := cache.Stats()

	if stats["size"] != 2 {
		t.Errorf("expected size 2, got %v", stats["size"])
	}
	if stats["ttl"] != "5m0s" {
		t.Errorf("expected ttl '5m0s', got %v", stats["ttl"])
	}
}

func TestMemoryCache_Expiration(t *testing.T) {
	cache := NewMemoryCache(50 * time.Millisecond)

	cache.Set("key1", "value1", 0) // Uses default TTL

	// Should be found immediately
	val, ok := cache.Get("key1")
	if !ok || val != "value1" {
		t.Error("expected to find key immediately")
	}

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Should be expired
	val, ok = cache.Get("key1")
	if ok {
		t.Error("expected key to be expired")
	}
}

func TestMemoryCache_ConcurrentAccess(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	done := make(chan bool)

	// Writer goroutine
	go func() {
		for i := 0; i < 100; i++ {
			cache.Set("key", i, 0)
		}
		done <- true
	}()

	// Reader goroutine
	go func() {
		for i := 0; i < 100; i++ {
			cache.Get("key")
		}
		done <- true
	}()

	// Wait for both to complete
	<-done
	<-done

	// Just verify no panics occurred
}

func TestMemoryCache_OverwriteValue(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)
	cache.Set("key1", "value2", 0)

	val, ok := cache.Get("key1")
	if !ok {
		t.Error("expected key to be found")
	}
	if val != "value2" {
		t.Errorf("expected value2, got %v", val)
	}
}

func TestMemoryCache_DifferentValueTypes(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Test different value types
	cache.Set("string", "hello", 0)
	cache.Set("int", 42, 0)
	cache.Set("float", 3.14, 0)
	cache.Set("bool", true, 0)
	cache.Set("slice", []int{1, 2, 3}, 0)
	cache.Set("map", map[string]int{"a": 1}, 0)

	if val, ok := cache.Get("string"); !ok || val != "hello" {
		t.Error("string value mismatch")
	}
	if val, ok := cache.Get("int"); !ok || val != 42 {
		t.Error("int value mismatch")
	}
	if val, ok := cache.Get("float"); !ok || val != 3.14 {
		t.Error("float value mismatch")
	}
	if val, ok := cache.Get("bool"); !ok || val != true {
		t.Error("bool value mismatch")
	}
}

func TestMemoryCache_DeleteNonExistent(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Should not panic when deleting non-existent key
	cache.Delete("nonexistent")

	// Verify cache is still functional
	cache.Set("key1", "value1", 0)
	if val, ok := cache.Get("key1"); !ok || val != "value1" {
		t.Error("cache should still work after deleting non-existent key")
	}
}

func TestMemoryCache_InvalidateEmpty(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Invalidate on empty cache should not panic
	cache.Invalidate("any:")

	// Cache should still be functional
	cache.Set("key1", "value1", 0)
	if _, ok := cache.Get("key1"); !ok {
		t.Error("cache should work after invalidate on empty")
	}
}

func TestMemoryCache_InvalidateNoMatch(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("user:1", "value1", 0)
	cache.Set("user:2", "value2", 0)

	// Invalidate with pattern that doesn't match anything
	cache.Invalidate("product:")

	// Original keys should still exist
	if _, ok := cache.Get("user:1"); !ok {
		t.Error("user:1 should still exist")
	}
	if _, ok := cache.Get("user:2"); !ok {
		t.Error("user:2 should still exist")
	}
}

func TestMemoryCache_InvalidateExactMatch(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("user:1", "value1", 0)
	cache.Set("user:12", "value12", 0)
	cache.Set("user:123", "value123", 0)

	// Invalidate with prefix "user:1" should match user:1, user:12, user:123
	cache.Invalidate("user:1")

	if _, ok := cache.Get("user:1"); ok {
		t.Error("user:1 should be invalidated")
	}
	if _, ok := cache.Get("user:12"); ok {
		t.Error("user:12 should be invalidated")
	}
	if _, ok := cache.Get("user:123"); ok {
		t.Error("user:123 should be invalidated")
	}
}

func TestMemoryCache_ClearEmpty(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Clear on empty cache should not panic
	cache.Clear()

	// Cache should still be functional
	cache.Set("key1", "value1", 0)
	if _, ok := cache.Get("key1"); !ok {
		t.Error("cache should work after clear on empty")
	}
}

func TestMemoryCache_StatsEmpty(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	stats := cache.Stats()

	if stats["size"] != 0 {
		t.Errorf("expected size 0, got %v", stats["size"])
	}
}

func TestMemoryCache_NilValue(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Setting nil value
	cache.Set("nil_key", nil, 0)

	val, ok := cache.Get("nil_key")
	if !ok {
		t.Error("expected key to be found")
	}
	if val != nil {
		t.Errorf("expected nil value, got %v", val)
	}
}

func TestMemoryCache_EmptyStringKey(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Empty string as key
	cache.Set("", "empty_key_value", 0)

	val, ok := cache.Get("")
	if !ok {
		t.Error("expected empty key to be found")
	}
	if val != "empty_key_value" {
		t.Errorf("expected 'empty_key_value', got %v", val)
	}
}

func TestMemoryCache_VeryLongKey(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	// Very long key
	longKey := ""
	for i := 0; i < 1000; i++ {
		longKey += "a"
	}

	cache.Set(longKey, "long_key_value", 0)

	val, ok := cache.Get(longKey)
	if !ok {
		t.Error("expected long key to be found")
	}
	if val != "long_key_value" {
		t.Errorf("expected 'long_key_value', got %v", val)
	}
}

func TestMemoryCache_ZeroTTL(t *testing.T) {
	cache := NewMemoryCache(0)

	// With zero default TTL, entries should expire immediately
	cache.Set("key1", "value1", 0)

	// The entry might or might not be found depending on timing
	// Just verify no panic
	cache.Get("key1")
}

func TestMemoryCache_MultipleClears(t *testing.T) {
	cache := NewMemoryCache(5 * time.Minute)

	cache.Set("key1", "value1", 0)
	cache.Clear()
	cache.Clear()
	cache.Clear()

	// Cache should still be functional
	cache.Set("key2", "value2", 0)
	if val, ok := cache.Get("key2"); !ok || val != "value2" {
		t.Error("cache should work after multiple clears")
	}
}
