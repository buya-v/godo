package cache

import (
	"context"
	"fmt"
	"sync"
)

// Manager manages multiple cache layers
type Manager struct {
	memory *MemoryCache
	redis  *RedisCache
	mu     sync.RWMutex
}

// NewManager creates a new cache manager
func NewManager(memory *MemoryCache, redis *RedisCache) *Manager {
	return &Manager{
		memory: memory,
		redis:  redis,
	}
}

// Get retrieves a value from cache (tries memory first, then Redis)
func (m *Manager) Get(ctx context.Context, key string) (interface{}, bool, error) {
	// Try memory cache first
	if m.memory != nil {
		if val, ok := m.memory.Get(key); ok {
			return val, true, nil
		}
	}
	
	// Try Redis cache
	if m.redis != nil {
		val, err := m.redis.Get(ctx, key)
		if err != nil {
			return nil, false, fmt.Errorf("redis get error: %w", err)
		}
		if val != nil {
			// Populate memory cache
			if m.memory != nil {
				m.memory.Set(key, val, 0)
			}
			return val, true, nil
		}
	}
	
	return nil, false, nil
}

// Set stores a value in all cache layers
func (m *Manager) Set(ctx context.Context, key string, value interface{}, ttl int) error {
	// Set in memory cache
	if m.memory != nil {
		m.memory.Set(key, value, 0) // Memory cache uses its own TTL
	}
	
	// Set in Redis cache
	if m.redis != nil {
		if err := m.redis.Set(ctx, key, value, 0); err != nil {
			return fmt.Errorf("redis set error: %w", err)
		}
	}
	
	return nil
}

// Delete removes a value from all cache layers
func (m *Manager) Delete(ctx context.Context, key string) error {
	if m.memory != nil {
		m.memory.Delete(key)
	}
	
	if m.redis != nil {
		if err := m.redis.Delete(ctx, key); err != nil {
			return fmt.Errorf("redis delete error: %w", err)
		}
	}
	
	return nil
}

// Invalidate invalidates cache entries matching a pattern
func (m *Manager) Invalidate(ctx context.Context, pattern string) error {
	if m.memory != nil {
		m.memory.Invalidate(pattern)
	}
	
	if m.redis != nil {
		if err := m.redis.Invalidate(ctx, pattern); err != nil {
			return fmt.Errorf("redis invalidate error: %w", err)
		}
	}
	
	return nil
}

// InvalidateExact deletes a single key from all cache layers.
func (m *Manager) InvalidateExact(ctx context.Context, key string) error {
	if m.memory != nil {
		m.memory.InvalidateExact(key)
	}

	if m.redis != nil {
		if err := m.redis.InvalidateExact(ctx, key); err != nil {
			return fmt.Errorf("redis invalidate exact error: %w", err)
		}
	}

	return nil
}

// InvalidatePrefix deletes a namespace prefix from all cache layers. The
// prefix is matched delimiter-safely: only the exact prefix key and keys
// beginning with prefix+cacheKeyDelimiter are removed.
func (m *Manager) InvalidatePrefix(ctx context.Context, prefix string) error {
	if m.memory != nil {
		m.memory.InvalidatePrefix(prefix)
	}

	if m.redis != nil {
		if err := m.redis.InvalidatePrefix(ctx, prefix); err != nil {
			return fmt.Errorf("redis invalidate prefix error: %w", err)
		}
	}

	return nil
}

// Clear clears all cache layers
func (m *Manager) Clear(ctx context.Context) error {
	if m.memory != nil {
		m.memory.Clear()
	}
	
	if m.redis != nil {
		if err := m.redis.Clear(ctx); err != nil {
			return fmt.Errorf("redis clear error: %w", err)
		}
	}
	
	return nil
}

