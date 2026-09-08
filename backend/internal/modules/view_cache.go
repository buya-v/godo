package modules

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// CachedView represents a cached view with metadata
type CachedView struct {
	ID        int
	Name      string
	Model     string
	Type      string
	Arch      string
	Priority  int
	Active    bool
	ExpiresAt time.Time
}

// ViewCache provides in-memory caching for views
type ViewCache struct {
	cache  map[string]*CachedView
	mu     sync.RWMutex
	ttl    time.Duration
	dbPool db.Querier
}

// NewViewCache creates a new view cache with the specified TTL
func NewViewCache(dbPool db.Querier, ttl time.Duration) *ViewCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute // Default TTL: 5 minutes
	}

	vc := &ViewCache{
		cache:  make(map[string]*CachedView),
		ttl:    ttl,
		dbPool: dbPool,
	}

	// Start background cleanup goroutine
	go vc.cleanupExpired()

	return vc
}

// cacheKey generates a cache key for a view
func (vc *ViewCache) cacheKey(model, viewType string, viewID *int) string {
	if viewID != nil {
		return fmt.Sprintf("view:%d", *viewID)
	}
	return fmt.Sprintf("view:%s:%s", model, viewType)
}

// Get retrieves a view from cache or database
func (vc *ViewCache) Get(ctx context.Context, model, viewType string, viewID *int) (*CachedView, error) {
	key := vc.cacheKey(model, viewType, viewID)

	// Try cache first
	vc.mu.RLock()
	cached, exists := vc.cache[key]
	vc.mu.RUnlock()

	if exists && time.Now().Before(cached.ExpiresAt) {
		// Cache hit - return cached view
		vc.recordHit()
		return cached, nil
	}

	// Cache miss or expired
	vc.recordMiss()

	// Cache miss or expired - load from database
	view, err := vc.loadFromDB(ctx, model, viewType, viewID)
	if err != nil {
		return nil, err
	}

	// Store in cache
	vc.mu.Lock()
	vc.cache[key] = view
	vc.mu.Unlock()

	return view, nil
}

// GetByID retrieves a view by ID from cache or database
func (vc *ViewCache) GetByID(ctx context.Context, viewID int) (*CachedView, error) {
	return vc.Get(ctx, "", "", &viewID)
}

// GetByModelAndType retrieves a view by model and type from cache or database
func (vc *ViewCache) GetByModelAndType(ctx context.Context, model, viewType string) (*CachedView, error) {
	return vc.Get(ctx, model, viewType, nil)
}

// loadFromDB loads a view from the database
func (vc *ViewCache) loadFromDB(ctx context.Context, model, viewType string, viewID *int) (*CachedView, error) {
	var query string
	var args []interface{}

	if viewID != nil {
		// Load by ID
		query = `
			SELECT id, name, model, type, arch, priority, active
			FROM ir_ui_view
			WHERE id = $1 AND active = true
			ORDER BY priority DESC
			LIMIT 1
		`
		args = []interface{}{*viewID}
	} else if model != "" && viewType != "" {
		// Load by model and type
		query = `
			SELECT id, name, model, type, arch, priority, active
			FROM ir_ui_view
			WHERE model = $1 AND type = $2 AND active = true
			ORDER BY priority DESC
			LIMIT 1
		`
		args = []interface{}{model, viewType}
	} else {
		return nil, fmt.Errorf("either viewID or model+viewType must be provided")
	}

	var view CachedView
	err := vc.dbPool.QueryRow(ctx, query, args...).Scan(
		&view.ID,
		&view.Name,
		&view.Model,
		&view.Type,
		&view.Arch,
		&view.Priority,
		&view.Active,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load view from database: %w", err)
	}

	// Set expiration time
	view.ExpiresAt = time.Now().Add(vc.ttl)

	return &view, nil
}

// Invalidate removes a view from cache
func (vc *ViewCache) Invalidate(model, viewType string, viewID *int) {
	key := vc.cacheKey(model, viewType, viewID)
	vc.mu.Lock()
	delete(vc.cache, key)
	vc.mu.Unlock()
}

// InvalidateByID removes a view by ID from cache
func (vc *ViewCache) InvalidateByID(viewID int) {
	vc.Invalidate("", "", &viewID)
}

// InvalidateByModel invalidates all views for a model
func (vc *ViewCache) InvalidateByModel(model string) {
	vc.mu.Lock()
	defer vc.mu.Unlock()

	for key, view := range vc.cache {
		if view.Model == model {
			delete(vc.cache, key)
		}
	}
}

// Clear removes all entries from the cache
func (vc *ViewCache) Clear() {
	vc.mu.Lock()
	vc.cache = make(map[string]*CachedView)
	vc.mu.Unlock()
}

// cleanupExpired periodically removes expired entries from cache
func (vc *ViewCache) cleanupExpired() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()
		vc.mu.Lock()
		for key, view := range vc.cache {
			if now.After(view.ExpiresAt) {
				delete(vc.cache, key)
			}
		}
		vc.mu.Unlock()
	}
}

// Stats returns cache statistics
type CacheStats struct {
	Size     int
	HitRate  float64
	MissRate float64
	Hits     int64
	Misses   int64
}

var (
	cacheHits   int64
	cacheMisses int64
	statsMu     sync.RWMutex
)

// recordHit records a cache hit
func (vc *ViewCache) recordHit() {
	statsMu.Lock()
	cacheHits++
	statsMu.Unlock()
}

// recordMiss records a cache miss
func (vc *ViewCache) recordMiss() {
	statsMu.Lock()
	cacheMisses++
	statsMu.Unlock()
}

// GetStats returns cache statistics
func (vc *ViewCache) GetStats() CacheStats {
	statsMu.RLock()
	hits := cacheHits
	misses := cacheMisses
	statsMu.RUnlock()

	vc.mu.RLock()
	size := len(vc.cache)
	vc.mu.RUnlock()

	total := hits + misses
	var hitRate, missRate float64
	if total > 0 {
		hitRate = float64(hits) / float64(total) * 100
		missRate = float64(misses) / float64(total) * 100
	}

	return CacheStats{
		Size:     size,
		HitRate:  hitRate,
		MissRate: missRate,
		Hits:     hits,
		Misses:   misses,
	}
}
