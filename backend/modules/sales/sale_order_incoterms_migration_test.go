package sales

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleOrderIncotermsMigration applies migration 000013, which adds the two
// stored sale.order columns that point an order at account.incoterms (incoterm
// and incoterm_location). It runs in a throwaway schema inside a transaction
// that rolls back, so the shared test database is untouched; account_incoterms
// is created in that schema so the foreign key resolves as it does after
// accounting's 000018 on a real database.
//
// Two schemas are exercised: one fresh sale_order, and one still carrying the
// early revision's incoterm column, which the migration renames in place.
func TestSaleOrderIncotermsMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	up, err := os.ReadFile("migrations/000013_sale_order_incoterms.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	down, err := os.ReadFile("migrations/000013_sale_order_incoterms.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}

	scenarios := []struct {
		name   string
		legacy bool
	}{
		{"fresh", false},
		{"legacy-incoterm-column", true},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			schema := fmt.Sprintf("saleincoterm_%d", time.Now().UnixNano())
			if _, err := tx.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
				t.Fatalf("create schema: %v", err)
			}
			if _, err := tx.Exec(ctx, `SET LOCAL search_path TO `+schema); err != nil {
				t.Fatalf("set search_path: %v", err)
			}
			saleOrderDDL := `CREATE TABLE sale_order (id serial PRIMARY KEY)`
			if scenario.legacy {
				saleOrderDDL = `CREATE TABLE sale_order (id serial PRIMARY KEY, incoterm integer)`
			}
			if _, err := tx.Exec(ctx, saleOrderDDL+`; CREATE TABLE account_incoterms (id serial PRIMARY KEY, code varchar(255), name varchar(255))`); err != nil {
				t.Fatalf("create prerequisite tables: %v", err)
			}

			hasColumn := func(name string) bool {
				t.Helper()
				var exists bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM information_schema.columns
					 WHERE table_schema = $1 AND table_name = 'sale_order' AND column_name = $2)`,
					schema, name).Scan(&exists); err != nil {
					t.Fatalf("check %s column: %v", name, err)
				}
				return exists
			}
			hasFK := func() bool {
				t.Helper()
				var exists bool
				if err := tx.QueryRow(ctx,
					`SELECT EXISTS (SELECT 1 FROM pg_constraint c
					 JOIN pg_class t ON t.oid = c.conrelid
					 JOIN pg_namespace n ON n.oid = t.relnamespace
					 WHERE c.conname = 'sale_order_incoterm_id_fkey' AND n.nspname = $1)`,
					schema).Scan(&exists); err != nil {
					t.Fatalf("check incoterm fk: %v", err)
				}
				return exists
			}

			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration: %v", err)
			}
			if !hasColumn("incoterm_id") || !hasColumn("incoterm_location") {
				t.Fatal("sale_order incoterm columns missing after the up migration")
			}
			if hasColumn("incoterm") {
				t.Error("the legacy sale_order.incoterm column survived the up migration")
			}
			if !hasFK() {
				t.Error("sale_order.incoterm_id foreign key missing after the up migration")
			}

			// A set incoterm and location round-trip, and the FK rejects a
			// dangling pointer.
			var incotermID int64
			if err := tx.QueryRow(ctx,
				`INSERT INTO account_incoterms (code, name) VALUES ('FOB', 'FREE ON BOARD') RETURNING id`).Scan(&incotermID); err != nil {
				t.Fatalf("insert incoterm: %v", err)
			}
			var orderID int64
			if err := tx.QueryRow(ctx,
				`INSERT INTO sale_order (incoterm_id, incoterm_location) VALUES ($1, 'Port of Shanghai') RETURNING id`,
				incotermID).Scan(&orderID); err != nil {
				t.Fatalf("insert order with incoterm: %v", err)
			}
			var gotIncoterm int64
			var gotLocation string
			if err := tx.QueryRow(ctx,
				`SELECT incoterm_id, incoterm_location FROM sale_order WHERE id = $1`, orderID).
				Scan(&gotIncoterm, &gotLocation); err != nil {
				t.Fatalf("read order incoterm: %v", err)
			}
			if gotIncoterm != incotermID || gotLocation != "Port of Shanghai" {
				t.Errorf("sale_order incoterm read back (%d, %q), want (%d, %q)", gotIncoterm, gotLocation, incotermID, "Port of Shanghai")
			}
			// The failing insert aborts the transaction, so guard it with a
			// savepoint and always roll back to it.
			if _, err := tx.Exec(ctx, `SAVEPOINT fk_check`); err != nil {
				t.Fatalf("savepoint: %v", err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO sale_order (incoterm_id) VALUES (999999999)`); err == nil {
				t.Error("sale_order accepted a dangling incoterm_id; the foreign key is not enforced")
			}
			if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT fk_check`); err != nil {
				t.Fatalf("rollback to savepoint: %v", err)
			}

			// Re-applying must be safe: one FK, columns intact, row unchanged.
			if _, err := tx.Exec(ctx, string(up)); err != nil {
				t.Fatalf("apply up migration a second time: %v", err)
			}
			var fkCount int
			if err := tx.QueryRow(ctx,
				`SELECT count(*) FROM pg_constraint c
				 JOIN pg_class t ON t.oid = c.conrelid
				 JOIN pg_namespace n ON n.oid = t.relnamespace
				 WHERE c.conname = 'sale_order_incoterm_id_fkey' AND n.nspname = $1`, schema).Scan(&fkCount); err != nil {
				t.Fatalf("recount incoterm fk: %v", err)
			}
			if fkCount != 1 {
				t.Errorf("sale_order incoterm fks after re-applying = %d, want 1", fkCount)
			}
			if err := tx.QueryRow(ctx,
				`SELECT incoterm_id, incoterm_location FROM sale_order WHERE id = $1`, orderID).
				Scan(&gotIncoterm, &gotLocation); err != nil {
				t.Fatalf("read order incoterm after re-applying: %v", err)
			}
			if gotIncoterm != incotermID || gotLocation != "Port of Shanghai" {
				t.Errorf("sale_order incoterm after re-applying = (%d, %q), want (%d, %q)", gotIncoterm, gotLocation, incotermID, "Port of Shanghai")
			}

			if _, err := tx.Exec(ctx, string(down)); err != nil {
				t.Fatalf("apply down migration: %v", err)
			}
			if hasColumn("incoterm_id") || hasColumn("incoterm_location") {
				t.Error("sale_order incoterm columns still present after the down migration")
			}
			if hasFK() {
				t.Error("sale_order incoterm foreign key still present after the down migration")
			}
		})
	}
}
