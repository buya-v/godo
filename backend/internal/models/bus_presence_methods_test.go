package models

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// busPresenceTestSchema mirrors the table base migration 000006_bus_presence
// creates. The hand-written shared test schema predates the bus module, so the
// test builds the table it needs (idempotently) rather than skip.
const busPresenceTestSchema = `
CREATE TABLE IF NOT EXISTS bus_presence (
	id SERIAL PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
	status VARCHAR,
	last_poll TIMESTAMP WITHOUT TIME ZONE,
	last_presence TIMESTAMP WITHOUT TIME ZONE
);
CREATE UNIQUE INDEX IF NOT EXISTS bus_presence_user_unique
	ON bus_presence (user_id) WHERE user_id IS NOT NULL;
`

// ensureBusPresenceTestModel registers the bus.presence declaration the base
// module registers in production. The internal/models test binary does not link
// the base module, so the test declares the same fields here.
func ensureBusPresenceTestModel(t *testing.T, reg *registry.Registry) {
	t.Helper()
	if reg.Exists("bus.presence") {
		return
	}
	fields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"user_id":       registry.NewField("user_id", "many2one", "Users", false, false, false, "res.users", "", "", "", nil),
		"last_poll":     registry.NewField("last_poll", "datetime", "Last Poll", false, false, false, "", "", "", "", nil),
		"last_presence": registry.NewField("last_presence", "datetime", "Last Presence", false, false, false, "", "", "", "", nil),
		"status": registry.NewField("status", "selection", "IM Status", false, false, false, "", "", "", "", nil).
			SetSelection("online", "Online", "away", "Away", "offline", "Offline"),
	}
	if err := reg.Register(registry.NewModel("bus.presence", "bus_presence", "User Presence", "", fields)); err != nil {
		t.Fatalf("register bus.presence test model: %v", err)
	}
}

// busPresenceNotifications reads the stored notifications on a channel in id
// order, decoded as presence messages.
func busPresenceNotifications(t *testing.T, ctx context.Context, pool *db.Pool, channel string) []bus.PresenceMessage {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT message FROM bus_bus WHERE channel = $1 ORDER BY id`, channel)
	if err != nil {
		t.Fatalf("read bus notifications: %v", err)
	}
	defer rows.Close()
	var out []bus.PresenceMessage
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatalf("scan bus notification: %v", err)
		}
		var message bus.PresenceMessage
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("decode bus notification %s: %v", raw, err)
		}
		out = append(out, message)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate bus notifications: %v", err)
	}
	return out
}

// TestBusPresenceUpdatePublishesNotification pins the reference behaviour
// measured on godo_ref_apps: bus.presence.update_presence writes one row per
// user and publishes one bus.bus/im_status_updated notification on the
// [res.partner, <partner_id>, presence] channel when the status is created or
// changes, and nothing when an update keeps the same status.
func TestBusPresenceUpdatePublishesNotification(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	if _, err := pool.Exec(context.Background(), busPresenceTestSchema); err != nil {
		t.Fatalf("create bus_presence test schema: %v", err)
	}
	testutil.RegisterTestModels(t, registry.GetRegistry())
	ensureBusPresenceTestModel(t, registry.GetRegistry())
	if err := RegisterMethods(pool, registry.GetRegistry()); err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	ctx := context.Background()
	uid := testutil.GetTestUserID(ctx, pool, t)
	partnerID := testutil.GetTestPartnerID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, partnerID, uid); err != nil {
		t.Fatalf("link user partner: %v", err)
	}

	channel := bus.PresenceChannel(partnerID)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// These tables are shared by the whole package; remove exactly the rows
		// this test creates, keyed by the user and channel it uses.
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM bus_presence WHERE user_id = $1`, uid); err != nil {
			t.Errorf("cleanup bus_presence: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM bus_bus WHERE channel = $1`, channel); err != nil {
			t.Errorf("cleanup bus_bus: %v", err)
		}
	})

	callCtx := env.WithEnv(ctx, env.New(ctx, pool, uid))
	updatePresence := func(t *testing.T, inactivityMS int64) {
		t.Helper()
		if _, err := operations.Call(callCtx, pool, registry.GetRegistry(), "bus.presence", "update_presence",
			[]int64{}, []interface{}{inactivityMS, "user_id", uid}, nil); err != nil {
			t.Fatalf("update_presence(%d): %v", inactivityMS, err)
		}
	}

	// The first call creates the row at "online" and announces it.
	updatePresence(t, 0)

	var status string
	var lastPoll, lastPresence time.Time
	if err := pool.QueryRow(ctx,
		`SELECT status, last_poll, last_presence FROM bus_presence WHERE user_id = $1`, uid).
		Scan(&status, &lastPoll, &lastPresence); err != nil {
		t.Fatalf("read presence row: %v", err)
	}
	if status != "online" {
		t.Errorf("presence status = %q, want online", status)
	}
	if lastPoll.IsZero() || lastPresence.IsZero() {
		t.Errorf("presence timestamps = %v / %v, want both set", lastPoll, lastPresence)
	}
	if lastPresence.After(lastPoll) {
		t.Errorf("last_presence %v is after last_poll %v", lastPresence, lastPoll)
	}

	notifications := busPresenceNotifications(t, ctx, pool, channel)
	if len(notifications) != 1 {
		t.Fatalf("bus notifications after first update = %d, want 1: %+v", len(notifications), notifications)
	}
	got := notifications[0]
	if got.Type != "bus.bus/im_status_updated" {
		t.Errorf("notification type = %q, want bus.bus/im_status_updated", got.Type)
	}
	if got.Payload.PresenceStatus != "online" || got.Payload.IMStatus != "online" {
		t.Errorf("notification payload = %+v, want presence_status and im_status online", got.Payload)
	}
	if got.Payload.PartnerID != partnerID {
		t.Errorf("notification partner_id = %d, want %d", got.Payload.PartnerID, partnerID)
	}

	// A second poll that keeps the status updates the row but sends nothing.
	updatePresence(t, 0)
	var rowCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM bus_presence WHERE user_id = $1`, uid).Scan(&rowCount); err != nil {
		t.Fatalf("count presence rows: %v", err)
	}
	if rowCount != 1 {
		t.Errorf("presence rows = %d, want 1", rowCount)
	}
	if notifications = busPresenceNotifications(t, ctx, pool, channel); len(notifications) != 1 {
		t.Errorf("bus notifications after unchanged update = %d, want 1", len(notifications))
	}

	// An inactivity period longer than the reference's 30-minute AWAY_TIMER
	// moves the same row to "away" and announces the change.
	updatePresence(t, busPresenceAwayTimerMS+1)
	if err := pool.QueryRow(ctx, `SELECT status FROM bus_presence WHERE user_id = $1`, uid).Scan(&status); err != nil {
		t.Fatalf("read presence status: %v", err)
	}
	if status != "away" {
		t.Errorf("presence status after inactivity = %q, want away", status)
	}
	notifications = busPresenceNotifications(t, ctx, pool, channel)
	if len(notifications) != 2 {
		t.Fatalf("bus notifications after status change = %d, want 2", len(notifications))
	}
	if p := notifications[1].Payload; p.PresenceStatus != "away" || p.IMStatus != "away" || p.PartnerID != partnerID {
		t.Errorf("away notification payload = %+v, want away/away/%d", p, partnerID)
	}
}
