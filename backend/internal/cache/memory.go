package cache

import (
	"strings"
	"sync"
	"time"
)

// cacheKeyDelimiter separates a cache namespace from the remainder of a key.
// InvalidatePrefix only removes keys that are exactly the prefix or that start
// with prefix+cacheKeyDelimiter, so a prefix such as "res.partner" does not
// also evict "res.partner2".
const cacheKeyDelimiter = ":"

// MemoryCache is an in-memory cache implementation
type MemoryCache struct {
	data      map[string]*cacheEntry
	mu        sync.RWMutex
	defaultTTL time.Duration
}

type cacheEntry struct {
	value      interface{}
	expiresAt  time.Time
}

// NewMemoryCache creates a new memory cache
func NewMemoryCache(defaultTTL time.Duration) *MemoryCache {
	cache := &MemoryCache{
		data:      make(map[string]*cacheEntry),
		defaultTTL: defaultTTL,
	}
	
	// Start cleanup goroutine
	go cache.cleanup()
	
	return cache
}

// Get retrieves a value from cache
func (c *MemoryCache) Get(key string) (interface{}, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	entry, exists := c.data[key]
	if !exists {
		return nil, false
	}
	
	// Check if expired
	if time.Now().After(entry.expiresAt) {
		return nil, false
	}
	
	return entry.value, true
}

// Set stores a value in cache
func (c *MemoryCache) Set(key string, value interface{}, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if ttl == 0 {
		ttl = c.defaultTTL
	}
	
	c.data[key] = &cacheEntry{
		value:     value,
		expiresAt: time.Now().Add(ttl),
	}
}

// Delete removes a value from cache
func (c *MemoryCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, key)
}

// Clear clears all cache entries
func (c *MemoryCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = make(map[string]*cacheEntry)
}

// Invalidate invalidates cache entries matching a pattern
func (c *MemoryCache) Invalidate(pattern string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	// Simple prefix matching
	for key := range c.data {
		if len(key) >= len(pattern) && key[:len(pattern)] == pattern {
			delete(c.data, key)
		}
	}
}

// InvalidateExact deletes a single cache key, if present.
func (c *MemoryCache) InvalidateExact(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, key)
}

// InvalidatePrefix deletes every key that is exactly prefix or that begins with
// prefix+cacheKeyDelimiter. Keys sharing the raw prefix but followed by a
// different character are left intact.
func (c *MemoryCache) InvalidatePrefix(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if prefix == "" {
		return
	}

	boundary := prefix + cacheKeyDelimiter
	for key := range c.data {
		if key == prefix || strings.HasPrefix(key, boundary) {
			delete(c.data, key)
		}
	}
}

// cleanup removes expired entries periodically
func (c *MemoryCache) cleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	
	for range ticker.C {
		c.mu.Lock()
		now := time.Now()
		for key, entry := range c.data {
			if now.After(entry.expiresAt) {
				delete(c.data, key)
			}
		}
		c.mu.Unlock()
	}
}

// Stats returns cache statistics
func (c *MemoryCache) Stats() map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	return map[string]interface{}{
		"size": len(c.data),
		"ttl":  c.defaultTTL.String(),
	}
}

