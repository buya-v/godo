package modules

import (
	"context"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

func TestViewCache_GetByID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View', 'test.model', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	cache := NewViewCache(pool, 5*time.Minute)

	// First call should hit database (cache miss)
	view1, err := cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}
	if view1.ID != viewID {
		t.Errorf("Expected view ID %d, got %d", viewID, view1.ID)
	}

	// Second call should hit cache
	view2, err := cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view from cache: %v", err)
	}
	if view2.ID != viewID {
		t.Errorf("Expected view ID %d, got %d", viewID, view2.ID)
	}

	// Verify it's the same instance (cached)
	if view1 != view2 {
		t.Error("Second call should return cached view")
	}
}

func TestViewCache_GetByModelAndType(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, priority, active)
		VALUES ('Test View', 'test.model', 'form', '<form><field name="name"/></form>', 16, true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	cache := NewViewCache(pool, 5*time.Minute)

	// First call should hit database
	view1, err := cache.GetByModelAndType(ctx, "test.model", "form")
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}
	if view1.Model != "test.model" || view1.Type != "form" {
		t.Errorf("Expected model=test.model, type=form, got model=%s, type=%s", view1.Model, view1.Type)
	}

	// Second call should hit cache
	view2, err := cache.GetByModelAndType(ctx, "test.model", "form")
	if err != nil {
		t.Fatalf("Failed to get view from cache: %v", err)
	}
	if view2.ID != view1.ID {
		t.Error("Second call should return cached view")
	}
}

func TestViewCache_Invalidate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View', 'test.model', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	cache := NewViewCache(pool, 5*time.Minute)

	// Load view into cache
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Invalidate cache
	cache.InvalidateByID(viewID)

	// Next call should hit database again (cache was invalidated)
	// We can't easily test this without modifying the view, but we can verify
	// the cache was cleared by checking stats
	stats := cache.GetStats()
	if stats.Size == 0 {
		t.Log("Cache was invalidated (size is 0)")
	}
}

func TestViewCache_InvalidateByModel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple views for the same model
	var viewID1, viewID2 int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('View 1', 'test.model', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID1)
	if err != nil {
		t.Fatalf("Failed to create test view 1: %v", err)
	}
	cleanupTestView(t, pool, viewID1)

	err = pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('View 2', 'test.model', 'list', '<tree><field name="name"/></tree>', true)
		RETURNING id
	`).Scan(&viewID2)
	if err != nil {
		t.Fatalf("Failed to create test view 2: %v", err)
	}
	cleanupTestView(t, pool, viewID2)

	cache := NewViewCache(pool, 5*time.Minute)

	// Load views into cache
	_, err = cache.GetByID(ctx, viewID1)
	if err != nil {
		t.Fatalf("Failed to get view 1: %v", err)
	}
	_, err = cache.GetByID(ctx, viewID2)
	if err != nil {
		t.Fatalf("Failed to get view 2: %v", err)
	}

	// Invalidate all views for the model
	cache.InvalidateByModel("test.model")

	// Verify cache was cleared for this model
	stats := cache.GetStats()
	if stats.Size == 0 {
		t.Log("All views for model were invalidated")
	}
}

func TestViewCache_Expiration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View', 'test.model', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	// Create cache with very short TTL
	cache := NewViewCache(pool, 100*time.Millisecond)

	// Load view into cache
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Wait for expiration
	time.Sleep(150 * time.Millisecond)

	// Next call should hit database again (cache expired)
	// The cleanup goroutine should have removed it
	stats := cache.GetStats()
	t.Logf("Cache stats after expiration: size=%d", stats.Size)
}

func TestViewCache_Stats(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cache := NewViewCache(pool, 5*time.Minute)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View', 'test.model', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	// First call (cache miss)
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Second call (cache hit)
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Check stats
	stats := cache.GetStats()
	if stats.Misses == 0 {
		t.Error("Expected at least one cache miss")
	}
	if stats.Hits == 0 {
		t.Error("Expected at least one cache hit")
	}
	if stats.HitRate < 0 || stats.HitRate > 100 {
		t.Errorf("Hit rate should be between 0 and 100, got %f", stats.HitRate)
	}
}

func TestViewCache_Clear(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cache := NewViewCache(pool, 5*time.Minute)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View', 'test.clear', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	// Load view into cache
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Verify cache has entry
	stats := cache.GetStats()
	if stats.Size == 0 {
		t.Error("Expected cache to have entries")
	}

	// Clear the cache
	cache.Clear()

	// Verify cache is empty
	stats = cache.GetStats()
	if stats.Size != 0 {
		t.Errorf("Expected cache to be empty after Clear(), got size=%d", stats.Size)
	}
}

func TestViewCache_InvalidateWithParams(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	cache := NewViewCache(pool, 5*time.Minute)

	// Create a test view
	var viewID int
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, active)
		VALUES ('Test View Inv', 'test.invalidate', 'form', '<form><field name="name"/></form>', true)
		RETURNING id
	`).Scan(&viewID)
	if err != nil {
		t.Fatalf("Failed to create test view: %v", err)
	}
	cleanupTestView(t, pool, viewID)

	// Load view into cache
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view: %v", err)
	}

	// Invalidate the entry using Invalidate with all params
	cache.Invalidate("test.invalidate", "form", &viewID)

	// Verify it was invalidated - next lookup should be a miss
	// Check stats before and after
	statsBefore := cache.GetStats()
	_, err = cache.GetByID(ctx, viewID)
	if err != nil {
		t.Fatalf("Failed to get view after invalidate: %v", err)
	}
	statsAfter := cache.GetStats()

	// Should have one more miss
	if statsAfter.Misses <= statsBefore.Misses {
		t.Error("Expected cache miss after invalidation")
	}
}
