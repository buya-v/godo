package cache

import (
	"context"
	"testing"
	"time"
)

func TestNewManager(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)

	if manager == nil {
		t.Error("expected non-nil manager")
	}
	if manager.memory != memory {
		t.Error("expected memory cache to be set")
	}
}

func TestManager_Get_MemoryOnly(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set a value in memory
	memory.Set("key1", "value1", 0)

	val, found, err := manager.Get(ctx, "key1")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !found {
		t.Error("expected key to be found")
	}
	if val != "value1" {
		t.Errorf("expected value1, got %v", val)
	}
}

func TestManager_Get_NotFound(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	val, found, err := manager.Get(ctx, "nonexistent")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if found {
		t.Error("expected key not to be found")
	}
	if val != nil {
		t.Errorf("expected nil value, got %v", val)
	}
}

func TestManager_Set_MemoryOnly(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	err := manager.Set(ctx, "key1", "value1", 0)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify it's in memory
	val, ok := memory.Get("key1")
	if !ok {
		t.Error("expected key to be in memory cache")
	}
	if val != "value1" {
		t.Errorf("expected value1, got %v", val)
	}
}

func TestManager_Delete_MemoryOnly(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	memory.Set("key1", "value1", 0)

	err := manager.Delete(ctx, "key1")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify it's deleted from memory
	_, ok := memory.Get("key1")
	if ok {
		t.Error("expected key to be deleted")
	}
}

func TestManager_Invalidate_MemoryOnly(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	memory.Set("user:1", "user1", 0)
	memory.Set("user:2", "user2", 0)
	memory.Set("product:1", "product1", 0)

	err := manager.Invalidate(ctx, "user:")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify user keys are deleted
	_, ok1 := memory.Get("user:1")
	_, ok2 := memory.Get("user:2")
	_, ok3 := memory.Get("product:1")

	if ok1 || ok2 {
		t.Error("expected user keys to be invalidated")
	}
	if !ok3 {
		t.Error("expected product key to remain")
	}
}

func TestManager_Clear_MemoryOnly(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	memory.Set("key1", "value1", 0)
	memory.Set("key2", "value2", 0)

	err := manager.Clear(ctx)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify all keys are deleted
	_, ok1 := memory.Get("key1")
	_, ok2 := memory.Get("key2")

	if ok1 || ok2 {
		t.Error("expected all keys to be cleared")
	}
}

func TestManager_NilCaches(t *testing.T) {
	// Manager with nil caches should not panic
	manager := NewManager(nil, nil)
	ctx := context.Background()

	// Get should return not found
	val, found, err := manager.Get(ctx, "key1")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if found {
		t.Error("expected not found with nil caches")
	}
	if val != nil {
		t.Errorf("expected nil value, got %v", val)
	}

	// Set should not error
	err = manager.Set(ctx, "key1", "value1", 0)
	if err != nil {
		t.Errorf("unexpected error on set: %v", err)
	}

	// Delete should not error
	err = manager.Delete(ctx, "key1")
	if err != nil {
		t.Errorf("unexpected error on delete: %v", err)
	}

	// Invalidate should not error
	err = manager.Invalidate(ctx, "prefix")
	if err != nil {
		t.Errorf("unexpected error on invalidate: %v", err)
	}

	// Clear should not error
	err = manager.Clear(ctx)
	if err != nil {
		t.Errorf("unexpected error on clear: %v", err)
	}
}

func TestManager_SetAndGet(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set through manager
	err := manager.Set(ctx, "key1", "value1", 0)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Get through manager
	val, found, err := manager.Get(ctx, "key1")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !found {
		t.Error("expected key to be found")
	}
	if val != "value1" {
		t.Errorf("expected value1, got %v", val)
	}
}

func TestManager_OnlyMemory(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set multiple values
	manager.Set(ctx, "key1", "value1", 0)
	manager.Set(ctx, "key2", "value2", 0)
	manager.Set(ctx, "key3", "value3", 0)

	// Verify all values
	for i := 1; i <= 3; i++ {
		key := "key" + string(rune('0'+i))
		expectedVal := "value" + string(rune('0'+i))
		val, found, err := manager.Get(ctx, key)
		if err != nil {
			t.Errorf("unexpected error for %s: %v", key, err)
		}
		if !found {
			t.Errorf("expected %s to be found", key)
		}
		if val != expectedVal {
			t.Errorf("expected %s, got %v", expectedVal, val)
		}
	}
}

func TestManager_DeleteNonExistent(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Delete non-existent key should not error
	err := manager.Delete(ctx, "nonexistent")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestManager_InvalidatePattern(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set keys with different prefixes
	manager.Set(ctx, "user:1:name", "Alice", 0)
	manager.Set(ctx, "user:1:email", "alice@test.com", 0)
	manager.Set(ctx, "user:2:name", "Bob", 0)
	manager.Set(ctx, "product:1:name", "Widget", 0)

	// Invalidate user:1 entries
	err := manager.Invalidate(ctx, "user:1")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// user:1 entries should be gone
	if _, found, _ := manager.Get(ctx, "user:1:name"); found {
		t.Error("user:1:name should be invalidated")
	}
	if _, found, _ := manager.Get(ctx, "user:1:email"); found {
		t.Error("user:1:email should be invalidated")
	}

	// user:2 and product should still exist
	if _, found, _ := manager.Get(ctx, "user:2:name"); !found {
		t.Error("user:2:name should still exist")
	}
	if _, found, _ := manager.Get(ctx, "product:1:name"); !found {
		t.Error("product:1:name should still exist")
	}
}

func TestManager_ClearAndReuse(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set some values
	manager.Set(ctx, "key1", "value1", 0)
	manager.Set(ctx, "key2", "value2", 0)

	// Clear
	err := manager.Clear(ctx)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify cleared
	if _, found, _ := manager.Get(ctx, "key1"); found {
		t.Error("key1 should be cleared")
	}

	// Set new values
	manager.Set(ctx, "key3", "value3", 0)

	// Verify new value works
	val, found, err := manager.Get(ctx, "key3")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !found {
		t.Error("key3 should be found")
	}
	if val != "value3" {
		t.Errorf("expected value3, got %v", val)
	}
}

func TestManager_DifferentValueTypes(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Set different types
	manager.Set(ctx, "string", "hello", 0)
	manager.Set(ctx, "int", 42, 0)
	manager.Set(ctx, "float", 3.14, 0)
	manager.Set(ctx, "bool", true, 0)
	manager.Set(ctx, "nil", nil, 0)

	// Verify types preserved
	tests := []struct {
		key      string
		expected interface{}
	}{
		{"string", "hello"},
		{"int", 42},
		{"float", 3.14},
		{"bool", true},
		{"nil", nil},
	}

	for _, tt := range tests {
		val, found, err := manager.Get(ctx, tt.key)
		if err != nil {
			t.Errorf("unexpected error for %s: %v", tt.key, err)
		}
		if !found {
			t.Errorf("expected %s to be found", tt.key)
		}
		if val != tt.expected {
			t.Errorf("for %s: expected %v, got %v", tt.key, tt.expected, val)
		}
	}
}

func TestManager_ConcurrentAccess(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	done := make(chan bool, 4)

	// Writer goroutine 1
	go func() {
		for i := 0; i < 100; i++ {
			manager.Set(ctx, "key1", i, 0)
		}
		done <- true
	}()

	// Writer goroutine 2
	go func() {
		for i := 0; i < 100; i++ {
			manager.Set(ctx, "key2", i, 0)
		}
		done <- true
	}()

	// Reader goroutine 1
	go func() {
		for i := 0; i < 100; i++ {
			manager.Get(ctx, "key1")
		}
		done <- true
	}()

	// Reader goroutine 2
	go func() {
		for i := 0; i < 100; i++ {
			manager.Get(ctx, "key2")
		}
		done <- true
	}()

	// Wait for all goroutines
	for i := 0; i < 4; i++ {
		<-done
	}

	// Just verify no panics occurred
}

func TestManager_EmptyKey(t *testing.T) {
	memory := NewMemoryCache(5 * time.Minute)
	manager := NewManager(memory, nil)
	ctx := context.Background()

	// Empty string key should work
	err := manager.Set(ctx, "", "empty_key_value", 0)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	val, found, err := manager.Get(ctx, "")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !found {
		t.Error("empty key should be found")
	}
	if val != "empty_key_value" {
		t.Errorf("expected 'empty_key_value', got %v", val)
	}
}
