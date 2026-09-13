package models

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestRecomputeSaleLineQtyDelivered exercises the stored qty_delivered update
// (APP-SALE-001) against real SQL. The tables live in a throwaway Postgres
// schema created inside a transaction that rolls back, so the shared test
// database and its module tables are untouched.
func TestRecomputeSaleLineQtyDelivered(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("qtyd_%d", time.Now().UnixNano())
	qtyDeliveredExec(t, txPool, `CREATE SCHEMA `+schema)
	qtyDeliveredExec(t, txPool, `SET LOCAL search_path TO `+schema)
	qtyDeliveredExec(t, txPool, `
		CREATE TABLE stock_location (id bigint PRIMARY KEY, usage text);
		CREATE TABLE sale_order_line (
			id bigint PRIMARY KEY,
			product_id bigint,
			qty_delivered numeric(15, 4) NOT NULL DEFAULT 0.0
		);
		CREATE TABLE stock_move (
			id bigint PRIMARY KEY,
			sale_line_id bigint,
			product_id bigint,
			quantity numeric(15, 4),
			state text,
			location_id bigint,
			location_dest_id bigint,
			origin_returned_move_id bigint,
			to_refund boolean
		);
		INSERT INTO stock_location (id, usage) VALUES (1, 'internal'), (2, 'customer'), (3, 'supplier');
		INSERT INTO sale_order_line (id, product_id, qty_delivered) VALUES (1, 100, 0), (2, 200, 0);
	`)

	insertMove(t, txPool, 1, 1, 100, 3, "done", 1, 2, 0, false)   // outbound to customer -> +3
	insertMove(t, txPool, 2, 1, 100, 5, "done", 1, 1, 0, false)   // internal -> ignored
	insertMove(t, txPool, 3, 1, 100, 7, "cancel", 1, 2, 0, false) // cancelled -> ignored
	insertMove(t, txPool, 4, 1, 100, 1, "done", 2, 1, 1, true)    // refunding return -> -1
	insertMove(t, txPool, 5, 1, 100, 2, "done", 2, 1, 1, false)   // non-refunding return -> ignored
	insertMove(t, txPool, 6, 1, 999, 9, "done", 1, 2, 0, false)   // other product -> ignored

	if err := RecomputeSaleLineQtyDelivered(ctx, txPool, 1); err != nil {
		t.Fatalf("recompute line 1: %v", err)
	}
	if got := qtyDeliveredOf(t, txPool, 1); got != 2 {
		t.Errorf("line 1 qty_delivered = %v, want 2 (3 outbound - 1 refunding return)", got)
	}

	// A line with no done moves reads 0, and a zero id is a no-op so callers can
	// pass an unset move.sale_line_id without a branch.
	if err := RecomputeSaleLineQtyDelivered(ctx, txPool, 2); err != nil {
		t.Fatalf("recompute line 2: %v", err)
	}
	if got := qtyDeliveredOf(t, txPool, 2); got != 0 {
		t.Errorf("line 2 qty_delivered = %v, want 0 with no moves", got)
	}
	if err := RecomputeSaleLineQtyDelivered(ctx, txPool, 0); err != nil {
		t.Fatalf("recompute zero id: %v", err)
	}
	if got := qtyDeliveredOf(t, txPool, 1); got != 2 {
		t.Errorf("line 1 qty_delivered = %v after a zero-id no-op, want 2", got)
	}
}

func qtyDeliveredExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func insertMove(t *testing.T, pool *db.Pool, id, saleLine, product int64, qty float64, state string, src, dst, origin int64, toRefund bool) {
	t.Helper()
	var originArg interface{}
	if origin != 0 {
		originArg = origin
	}
	qtyDeliveredExec(t, pool,
		`INSERT INTO stock_move
			(id, sale_line_id, product_id, quantity, state, location_id, location_dest_id, origin_returned_move_id, to_refund)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, saleLine, product, qty, state, src, dst, originArg, toRefund)
}

func qtyDeliveredOf(t *testing.T, pool *db.Pool, saleLineID int64) float64 {
	t.Helper()
	var delivered float64
	if err := pool.QueryRow(context.Background(),
		`SELECT qty_delivered::float8 FROM sale_order_line WHERE id = $1`, saleLineID).Scan(&delivered); err != nil {
		t.Fatalf("read line %d qty_delivered: %v", saleLineID, err)
	}
	return delivered
}
