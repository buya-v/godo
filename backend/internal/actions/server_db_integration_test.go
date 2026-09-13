package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// act003Setup builds an isolated fixture for ACT-003 DB-backed executor tests:
// a shared, migrated PostgreSQL pool and a fresh registry carrying the base
// fixture models (res.partner, ir.model). Every fixture name is suffixed so
// repeated runs against the persistent shared test database never collide.
func act003Setup(t *testing.T) (ctx context.Context, pool *db.Pool, reg *registry.Registry, suffix string) {
	t.Helper()

	ctx = context.Background()
	pool = testutil.SharedTestDB(t)
	reg = registry.NewRegistry()
	testutil.RegisterTestModels(t, reg)
	suffix = fmt.Sprintf("act003_%d_%d", os.Getpid(), time.Now().UnixNano())
	return ctx, pool, reg, suffix
}

// ensureResPartnerModelID returns the ir_model row id for res.partner, creating
// it if a previous run left none behind (the row is shared metadata and is not
// removed on cleanup).
func ensureResPartnerModelID(t *testing.T, ctx context.Context, pool *db.Pool) int64 {
	t.Helper()
	var modelID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_model (model, name, state)
		VALUES ('res.partner', 'Partners', 'manual')
		ON CONFLICT (model) DO UPDATE SET model = EXCLUDED.model
		RETURNING id
	`).Scan(&modelID); err != nil {
		t.Fatalf("seed ir_model res.partner: %v", err)
	}
	return modelID
}

// insertServerAction inserts an ir.actions.server row and registers its id for
// deletion when the test finishes.
func insertServerAction(t *testing.T, ctx context.Context, pool *db.Pool, name, state string, crudModelID int64, value string) int64 {
	t.Helper()
	var actionID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_actions_server (name, state, crud_model_id, value, active)
		VALUES ($1, $2, $3, $4, TRUE)
		RETURNING id
	`, name, state, crudModelID, value).Scan(&actionID); err != nil {
		t.Fatalf("insert ir_actions_server %s: %v", state, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM ir_actions_server WHERE id = $1", actionID); err != nil {
			t.Logf("cleanup ir_actions_server %d: %v", actionID, err)
		}
	})
	return actionID
}

// TestCoerceInt64_TypedSemantics pins the typed-value contract the executor
// relies on: INTEGER columns scanned by pgx arrive as int32, JSON-decoded
// numbers arrive as float64, and both must coerce to int64 without panicking;
// non-numeric values must resolve to 0 (meaning "absent").
func TestCoerceInt64_TypedSemantics(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value interface{}
		want  int64
	}{
		{"int64", int64(7), 7},
		{"int32 (pgx INTEGER column)", int32(8), 8},
		{"int16", int16(9), 9},
		{"int", int(10), 10},
		{"float64 truncates toward zero", float64(11.9), 11},
		{"float32 truncates toward zero", float32(12.7), 12},
		{"string is not numeric", "5", 0},
		{"nil is absent", nil, 0},
		{"bool is not numeric", true, 0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := coerceInt64(tc.value); got != tc.want {
				t.Fatalf("coerceInt64(%v) = %d, want %d", tc.value, got, tc.want)
			}
		})
	}
}

// TestServerActionObjectCreate_DBBacked drives a real ir.actions.server row
// through the executor's object_create state against PostgreSQL. The action row
// is read back through operations.ReadOne, so the INTEGER crud_model_id column
// is surfaced as int32 (pgx default) and exercises the coerceInt64 fallback;
// before that fix the create path rejected the row with "no crud_model_id
// defined". The action is given an active record, without which the reference's
// runner no-ops (see TestServerActionObjectCreate_NoActiveRecordIsNoOp_DBBacked).
func TestServerActionObjectCreate_DBBacked(t *testing.T) {
	ctx, pool, reg, suffix := act003Setup(t)
	modelID := ensureResPartnerModelID(t, ctx, pool)

	partnerName := "ACT-003 Create " + suffix
	value, err := json.Marshal(map[string]string{
		"name":  partnerName,
		"email": fmt.Sprintf("act003-create-%s@example.com", suffix),
	})
	if err != nil {
		t.Fatalf("marshal create value: %v", err)
	}

	actionID := insertServerAction(t, ctx, pool, "ACT-003 create "+suffix, string(ActionTypeObjectCreate), modelID, string(value))

	executor := NewServerActionExecutor(pool, reg)
	// object_create only acts when the action carries an active record, so give
	// it one; the reference resolves the target from the action's crud_model_id.
	result, err := executor.Execute(ctx, actionID, &ActionContext{ActiveID: 1, ActiveIDs: []int64{1}})
	if err != nil {
		t.Fatalf("execute object_create server action: %v", err)
	}

	res, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("result type = %T, want map[string]interface{}", result)
	}
	if res["model"] != "res.partner" {
		t.Fatalf("result model = %v, want res.partner", res["model"])
	}
	createdID, ok := res["id"].(int64)
	if !ok || createdID <= 0 {
		t.Fatalf("result id = %#v, want positive int64", res["id"])
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM res_partner WHERE id = $1", createdID); err != nil {
			t.Logf("cleanup created partner %d: %v", createdID, err)
		}
	})

	var persistedName string
	if err := pool.QueryRow(ctx, "SELECT name FROM res_partner WHERE id = $1", createdID).Scan(&persistedName); err != nil {
		t.Fatalf("read persisted partner %d: %v", createdID, err)
	}
	if persistedName != partnerName {
		t.Fatalf("persisted name = %q, want %q", persistedName, partnerName)
	}
}

// TestServerActionObjectCreate_NoActiveRecordIsNoOp_DBBacked pins the reference's
// object_create runner on a real action row: with no active record the executor
// returns false and creates nothing, even though the action is otherwise valid.
func TestServerActionObjectCreate_NoActiveRecordIsNoOp_DBBacked(t *testing.T) {
	ctx, pool, reg, suffix := act003Setup(t)
	modelID := ensureResPartnerModelID(t, ctx, pool)

	partnerName := "ACT-003 NoOp Create " + suffix
	value, err := json.Marshal(map[string]string{"name": partnerName})
	if err != nil {
		t.Fatalf("marshal create value: %v", err)
	}
	actionID := insertServerAction(t, ctx, pool, "ACT-003 noop create "+suffix, string(ActionTypeObjectCreate), modelID, string(value))

	executor := NewServerActionExecutor(pool, reg)
	result, err := executor.Execute(ctx, actionID, &ActionContext{})
	if err != nil {
		t.Fatalf("execute object_create without active record: %v", err)
	}
	if result != false {
		t.Fatalf("result = %#v, want false", result)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_partner WHERE name = $1", partnerName).Scan(&count); err != nil {
		t.Fatalf("count partners named %q: %v", partnerName, err)
	}
	if count != 0 {
		t.Fatalf("object_create created %d partner(s) without an active record; want 0", count)
	}
}

// TestServerActionObjectWrite_DBBacked drives an object_write action against
// two existing records, verifying the executor updates every active_id through
// the crud_model_id target-model resolution and persists the JSON value.
func TestServerActionObjectWrite_DBBacked(t *testing.T) {
	ctx, pool, reg, suffix := act003Setup(t)
	modelID := ensureResPartnerModelID(t, ctx, pool)

	var ids []int64
	for i := 0; i < 2; i++ {
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO res_partner (name, email, active)
			VALUES ($1, $2, TRUE)
			RETURNING id
		`, fmt.Sprintf("ACT-003 Write Target %d %s", i, suffix), fmt.Sprintf("act003-write-%d-%s@example.com", i, suffix)).Scan(&id); err != nil {
			t.Fatalf("insert write target %d: %v", i, err)
		}
		ids = append(ids, id)
		t.Cleanup(func() {
			if _, err := pool.Exec(context.Background(), "DELETE FROM res_partner WHERE id = $1", id); err != nil {
				t.Logf("cleanup write target %d: %v", id, err)
			}
		})
	}

	city := "ACT-003 City " + suffix
	value, err := json.Marshal(map[string]string{"city": city})
	if err != nil {
		t.Fatalf("marshal write value: %v", err)
	}
	actionID := insertServerAction(t, ctx, pool, "ACT-003 write "+suffix, string(ActionTypeObjectWrite), modelID, string(value))

	executor := NewServerActionExecutor(pool, reg)
	result, err := executor.Execute(ctx, actionID, &ActionContext{
		ActiveID:    ids[0],
		ActiveIDs:   ids,
		ActiveModel: "res.partner",
	})
	if err != nil {
		t.Fatalf("execute object_write server action: %v", err)
	}

	res, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("result type = %T, want map[string]interface{}", result)
	}
	if res["model"] != "res.partner" {
		t.Fatalf("result model = %v, want res.partner", res["model"])
	}
	if updated, ok := res["updated"].(int); !ok || updated != len(ids) {
		t.Fatalf("result updated = %#v, want %d", res["updated"], len(ids))
	}

	for _, id := range ids {
		var got string
		if err := pool.QueryRow(ctx, "SELECT city FROM res_partner WHERE id = $1", id).Scan(&got); err != nil {
			t.Fatalf("read partner %d after write: %v", id, err)
		}
		if got != city {
			t.Fatalf("partner %d city = %q, want %q", id, got, city)
		}
	}
}

// TestServerActionObjectWrite_NoActiveRecordIsNoOp_DBBacked pins the reference's
// object_write runner on a real action row: with no active record the executor
// returns false and leaves the target row untouched, instead of raising
// "no active records to update".
func TestServerActionObjectWrite_NoActiveRecordIsNoOp_DBBacked(t *testing.T) {
	ctx, pool, reg, suffix := act003Setup(t)
	modelID := ensureResPartnerModelID(t, ctx, pool)

	var id int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, city, active)
		VALUES ($1, $2, TRUE)
		RETURNING id
	`, "ACT-003 NoOp Write "+suffix, "before").Scan(&id); err != nil {
		t.Fatalf("insert write target: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM res_partner WHERE id = $1", id); err != nil {
			t.Logf("cleanup write target %d: %v", id, err)
		}
	})

	value, err := json.Marshal(map[string]string{"city": "after"})
	if err != nil {
		t.Fatalf("marshal write value: %v", err)
	}
	actionID := insertServerAction(t, ctx, pool, "ACT-003 noop write "+suffix, string(ActionTypeObjectWrite), modelID, string(value))

	executor := NewServerActionExecutor(pool, reg)
	result, err := executor.Execute(ctx, actionID, &ActionContext{})
	if err != nil {
		t.Fatalf("execute object_write without active record: %v", err)
	}
	if result != false {
		t.Fatalf("result = %#v, want false", result)
	}

	var got string
	if err := pool.QueryRow(ctx, "SELECT city FROM res_partner WHERE id = $1", id).Scan(&got); err != nil {
		t.Fatalf("read partner %d after no-op write: %v", id, err)
	}
	if got != "before" {
		t.Fatalf("partner %d city = %q, want it untouched (\"before\")", id, got)
	}
}
