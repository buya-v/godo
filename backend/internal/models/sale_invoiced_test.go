package models

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestRecomputeSaleLineQtyInvoiced exercises the stored qty_invoiced recompute
// (APP-SALE-001) against real SQL: it sums the linked non-cancelled invoice
// lines, adding an out_invoice line and subtracting an out_refund line, so
// cancelling an invoice drops the quantity again and posting keeps it. The
// tables live in a throwaway Postgres schema created inside a transaction that
// rolls back, so the shared test database and its module tables are untouched.
func TestRecomputeSaleLineQtyInvoiced(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("qtyi_%d", time.Now().UnixNano())
	invoicedExec(t, txPool, `CREATE SCHEMA `+schema)
	invoicedExec(t, txPool, `SET LOCAL search_path TO `+schema)
	invoicedExec(t, txPool, `
		CREATE TABLE sale_order_line (
			id bigint PRIMARY KEY,
			qty_invoiced numeric(15, 4) NOT NULL DEFAULT 0.0
		);
		CREATE TABLE account_move (id bigint PRIMARY KEY, move_type text, state text);
		CREATE TABLE account_move_line (id bigint PRIMARY KEY, move_id bigint, quantity numeric(15, 4));
		CREATE TABLE sale_order_line_invoice_rel (invoice_line_id bigint, order_line_id bigint);
		INSERT INTO sale_order_line (id, qty_invoiced) VALUES (1, 0), (2, 0);
		INSERT INTO account_move (id, move_type, state) VALUES
			(1, 'out_invoice', 'draft'), (2, 'out_invoice', 'posted'),
			(3, 'out_invoice', 'cancel'), (4, 'out_refund', 'draft');
		INSERT INTO account_move_line (id, move_id, quantity) VALUES
			(11, 1, 5), (12, 2, 3), (13, 3, 7), (14, 4, 2);
		INSERT INTO sale_order_line_invoice_rel (invoice_line_id, order_line_id) VALUES
			(11, 1), (12, 1), (13, 1), (14, 1);
	`)

	if err := RecomputeSaleLineQtyInvoiced(ctx, txPool, 1); err != nil {
		t.Fatalf("recompute line 1: %v", err)
	}
	// draft 5 + posted 3, cancelled 7 excluded, refund -2.
	if got := qtyInvoicedOf(t, txPool, 1); got != 6 {
		t.Errorf("line 1 qty_invoiced = %v, want 6 (5 draft + 3 posted - 2 refund)", got)
	}

	// Cancelling a move is a state change, so the hook recomputes every linked
	// order line from the remaining non-cancelled invoice lines.
	invoicedExec(t, txPool, `UPDATE account_move SET state = 'cancel' WHERE id = 2`)
	if err := recomputeSaleLineQtyInvoicedForMoves(ctx, txPool, []int64{2}); err != nil {
		t.Fatalf("recompute for move 2: %v", err)
	}
	if got := qtyInvoicedOf(t, txPool, 1); got != 3 {
		t.Errorf("line 1 qty_invoiced = %v after cancelling the posted move, want 3 (5 - 2)", got)
	}

	invoicedExec(t, txPool, `UPDATE account_move SET state = 'cancel' WHERE id = 1`)
	if err := recomputeSaleLineQtyInvoicedForMoves(ctx, txPool, []int64{1}); err != nil {
		t.Fatalf("recompute for move 1: %v", err)
	}
	if got := qtyInvoicedOf(t, txPool, 1); got != -2 {
		t.Errorf("line 1 qty_invoiced = %v after cancelling the draft move, want -2 (refund only)", got)
	}

	// A line with no links reads 0, an unknown move selects nothing, and a zero
	// id is a no-op so callers can pass an unset link without a branch.
	if err := RecomputeSaleLineQtyInvoiced(ctx, txPool, 2); err != nil {
		t.Fatalf("recompute line 2: %v", err)
	}
	if got := qtyInvoicedOf(t, txPool, 2); got != 0 {
		t.Errorf("line 2 qty_invoiced = %v, want 0 with no linked invoice lines", got)
	}
	if err := recomputeSaleLineQtyInvoicedForMoves(ctx, txPool, []int64{99}); err != nil {
		t.Fatalf("recompute for an unknown move: %v", err)
	}
	if err := RecomputeSaleLineQtyInvoiced(ctx, txPool, 0); err != nil {
		t.Fatalf("recompute zero id: %v", err)
	}
	if got := qtyInvoicedOf(t, txPool, 1); got != -2 {
		t.Errorf("line 1 qty_invoiced = %v after no-op calls, want -2", got)
	}
}

func invoicedExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func qtyInvoicedOf(t *testing.T, pool *db.Pool, saleLineID int64) float64 {
	t.Helper()
	var invoiced float64
	if err := pool.QueryRow(context.Background(),
		`SELECT qty_invoiced::float8 FROM sale_order_line WHERE id = $1`, saleLineID).Scan(&invoiced); err != nil {
		t.Fatalf("read line %d qty_invoiced: %v", saleLineID, err)
	}
	return invoiced
}
