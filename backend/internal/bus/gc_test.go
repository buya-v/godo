package bus_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/cron"
	"github.com/buya-v/godo/internal/db"
)

// applyMigrationFile runs one shipped migration file against the shared test
// database, the way busTestPool runs 000061. testutil's inline schema does not
// run backend/migrations, so a test that needs a migration applies it itself.
func applyMigrationFile(t *testing.T, pool *db.Pool, path string) {
	t.Helper()
	migration, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	if _, err := pool.Exec(context.Background(), string(migration)); err != nil {
		t.Fatalf("apply migration %s: %v", path, err)
	}
}

// insertBusRow stores a notification with an explicit create_date so a test can
// age it past the retention window without waiting.
func insertBusRow(t *testing.T, pool *db.Pool, channel string, createDate time.Time) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO bus_bus (channel, message, create_date) VALUES ($1, '{}'::jsonb, $2) RETURNING id`,
		channel, createDate).Scan(&id); err != nil {
		t.Fatalf("insert bus row on %s: %v", channel, err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM bus_bus WHERE id = $1`, id) })
	return id
}

func busRowExists(t *testing.T, pool *db.Pool, id int64) bool {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM bus_bus WHERE id = $1)`, id).Scan(&exists); err != nil {
		t.Fatalf("check bus row %d: %v", id, err)
	}
	return exists
}

// TestBusGCCronRow checks migration 000062 schedules the GC under the same
// model.method the runtime handler is registered as, so the scheduler can find
// the handler.
func TestBusGCCronRow(t *testing.T) {
	pool := busTestPool(t)
	applyMigrationFile(t, pool, "../../migrations/000062_bus_gc_cron.up.sql")

	var count int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM ir_cron WHERE model_name = 'bus.bus' AND code = '_gc_messages' AND active`,
	).Scan(&count); err != nil {
		t.Fatalf("count bus gc cron: %v", err)
	}
	if count != 1 {
		t.Fatalf("active bus gc cron rows = %d, want 1", count)
	}
	if bus.GCMethod != "bus.bus._gc_messages" {
		t.Fatalf("bus.GCMethod = %q, want bus.bus._gc_messages", bus.GCMethod)
	}
}

// TestGCPrunesExpiredNotifications checks the retention window: GC deletes a
// notification older than the window, keeps a fresh one and reports what it
// removed.
func TestGCPrunesExpiredNotifications(t *testing.T) {
	pool := busTestPool(t)
	channel := "gc-test-" + uniqueBody(t)

	expiredID := insertBusRow(t, pool, channel, time.Now().Add(-2*time.Hour))
	freshID := publish(t, pool, channel, uniqueBody(t))

	removed, err := bus.GC(context.Background(), pool, time.Hour)
	if err != nil {
		t.Fatalf("bus.GC: %v", err)
	}
	if removed < 1 {
		t.Fatalf("bus.GC removed %d rows, want at least the expired one", removed)
	}
	if busRowExists(t, pool, expiredID) {
		t.Fatalf("notification older than the window survived GC")
	}
	if !busRowExists(t, pool, freshID) {
		t.Fatalf("fresh notification was pruned by GC")
	}
}

// TestGCUsesDefaultRetentionWhenUnset checks that a non-positive retention
// falls back to the reference's 24-hour default: a 25-hour-old notification
// expires while a just-published one stays.
func TestGCUsesDefaultRetentionWhenUnset(t *testing.T) {
	pool := busTestPool(t)
	channel := "gc-default-" + uniqueBody(t)

	expiredID := insertBusRow(t, pool, channel, time.Now().Add(-25*time.Hour))
	freshID := publish(t, pool, channel, uniqueBody(t))

	if _, err := bus.GC(context.Background(), pool, 0); err != nil {
		t.Fatalf("bus.GC with default retention: %v", err)
	}
	if busRowExists(t, pool, expiredID) {
		t.Fatalf("notification older than the 24h default survived GC")
	}
	if !busRowExists(t, pool, freshID) {
		t.Fatalf("fresh notification was pruned by the default retention")
	}
}

// TestBusGCCronRunsHandler checks the whole schedule wiring: binding the
// handler to a scheduler and triggering the migration's own row runs bus.GC, so
// an expired notification is gone after the cron fires.
func TestBusGCCronRunsHandler(t *testing.T) {
	pool := busTestPool(t)
	applyMigrationFile(t, pool, "../../migrations/000062_bus_gc_cron.up.sql")
	ctx := context.Background()

	channel := "gc-cron-" + uniqueBody(t)
	expiredID := insertBusRow(t, pool, channel, time.Now().Add(-25*time.Hour))

	var id int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM ir_cron WHERE model_name = 'bus.bus' AND code = '_gc_messages' ORDER BY id LIMIT 1`,
	).Scan(&id); err != nil {
		t.Fatalf("load bus gc cron row: %v", err)
	}

	scheduler := cron.InitScheduler(pool)
	bus.RegisterCron(scheduler, pool)
	if err := scheduler.TriggerJob(ctx, id); err != nil {
		t.Fatalf("trigger bus gc cron: %v", err)
	}
	if busRowExists(t, pool, expiredID) {
		t.Fatalf("expired notification survived the scheduled GC")
	}
}
