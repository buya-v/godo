package computed

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// A non-stored computed field has no column, so recomputation must not try to
// write one. res.partner.display_name is declared store=false and matches the
// reference, which has no display_name column either; before this guard every
// partner write logged `column "display_name" ... does not exist` as a warning
// that nothing surfaced. Read computes such a field per record instead.
func TestRecomputeSkipsNonStoredComputedField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// A table with no column for the computed field, exactly like res_partner.
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_unstored_compute (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255)
		)
	`); err != nil {
		t.Fatalf("failed to create test table: %v", err)
	}

	var recordID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO test_unstored_compute (name) VALUES ($1) RETURNING id`,
		"Partner",
	).Scan(&recordID); err != nil {
		t.Fatalf("failed to insert test record: %v", err)
	}

	const model = "test.unstored.compute"
	fields := map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		// store=false: computed on read, never persisted.
		"display_name": registry.NewField("display_name", "char", "Display Name",
			false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel(model, "test_unstored_compute", "Unstored Compute", "", fields),
	); err != nil {
		t.Fatalf("failed to register test model: %v", err)
	}

	computed := false
	GetMethodRegistry().Register(model, "display_name",
		func(ctx context.Context, id int64, record map[string]interface{}) (interface{}, error) {
			computed = true
			return "computed", nil
		})

	rm := NewRecomputeManager(pool)
	if err := rm.Recompute(ctx, model, "test_unstored_compute", "display_name", []int64{recordID}); err != nil {
		t.Fatalf("recomputing a non-stored field must not fail: %v", err)
	}

	if computed {
		t.Error("a non-stored field was computed for persistence; the value is discarded, so the work should be skipped")
	}
}

// The counterpart: a computed field the model declares as stored must still be
// written, so the guard cannot be a blanket skip.
func TestRecomputePersistsStoredComputedField(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_stored_compute (
			id SERIAL PRIMARY KEY,
			price DECIMAL(10, 2),
			quantity INTEGER,
			total DECIMAL(10, 2)
		)
	`); err != nil {
		t.Fatalf("failed to create test table: %v", err)
	}

	var recordID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO test_stored_compute (price, quantity) VALUES ($1, $2) RETURNING id`,
		10.5, 2,
	).Scan(&recordID); err != nil {
		t.Fatalf("failed to insert test record: %v", err)
	}

	const model = "test.stored.compute"
	fields := map[string]*registry.Field{
		"price":    registry.NewField("price", "float", "Price", false, false, true, "", "", "", "", nil),
		"quantity": registry.NewField("quantity", "integer", "Quantity", false, false, true, "", "", "", "", nil),
		// store=true: has a column and must be written.
		"total": registry.NewField("total", "float", "Total",
			false, true, true, "", "", "", "_compute_total", []string{"price", "quantity"}),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel(model, "test_stored_compute", "Stored Compute", "", fields),
	); err != nil {
		t.Fatalf("failed to register test model: %v", err)
	}

	GetMethodRegistry().Register(model, "total",
		func(ctx context.Context, id int64, record map[string]interface{}) (interface{}, error) {
			return toFloat64(record["price"]) * toFloat64(record["quantity"]), nil
		})

	rm := NewRecomputeManager(pool)
	if err := rm.Recompute(ctx, model, "test_stored_compute", "total", []int64{recordID}); err != nil {
		t.Fatalf("failed to recompute a stored field: %v", err)
	}

	var total float64
	if err := pool.QueryRow(ctx, `SELECT total FROM test_stored_compute WHERE id = $1`, recordID).Scan(&total); err != nil {
		t.Fatalf("failed to read the computed value: %v", err)
	}
	if total != 21.0 {
		t.Errorf("expected total 21.0, got %f", total)
	}
}
