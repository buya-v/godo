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
