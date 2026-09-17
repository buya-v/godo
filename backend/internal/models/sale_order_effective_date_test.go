package models

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestRecomputeSaleOrderEffectiveDate pins APP-ACC-001l against real SQL in a
// rolled-back schema: sale.order.effective_date is the minimum date_done over
// the order's done stock.picking rows whose destination location usage is
// 'customer'. A transfer completed later (the backorder case) must not move
// the value away from the earlier one, a non-done transfer and a transfer to a
// non-customer location must not contribute, and an order with no qualifying
// transfer must stay unset.
func TestRecomputeSaleOrderEffectiveDate(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("effdate_%d", time.Now().UnixNano())
	invoicedExec(t, txPool, `CREATE SCHEMA `+schema)
	invoicedExec(t, txPool, `SET LOCAL search_path TO `+schema)
	invoicedExec(t, txPool, `
		CREATE TABLE sale_order (
			id bigint PRIMARY KEY,
			effective_date timestamp,
			write_date timestamp
		);
		CREATE TABLE stock_location (
			id bigint PRIMARY KEY,
			usage text
		);
		CREATE TABLE stock_picking (
			id bigint PRIMARY KEY,
			sale_id bigint,
			state text,
			date_done timestamp,
			location_dest_id bigint
		);
		CREATE TABLE sale_order_line (
			id bigint PRIMARY KEY,
			order_id bigint
		);
		CREATE TABLE account_move (
			id bigint PRIMARY KEY,
			delivery_date date,
			state text,
			write_date timestamp
		);
		CREATE TABLE account_move_line (
			id bigint PRIMARY KEY,
			move_id bigint
		);
		CREATE TABLE sale_order_line_invoice_rel (
			invoice_line_id bigint,
			order_line_id bigint
		);
		INSERT INTO sale_order (id) VALUES (1), (2), (3), (4);
		INSERT INTO stock_location (id, usage) VALUES (10, 'customer'), (11, 'internal');
		INSERT INTO stock_picking (id, sale_id, state, date_done, location_dest_id) VALUES
			(100, 1, 'done',     '2026-01-01 08:00:00', 10),
			(101, 1, 'done',     '2026-01-02 09:30:00', 10),
			(102, 1, 'done',     '2026-01-03 10:00:00', 11),
			(103, 1, 'assigned', '2025-12-31 07:00:00', 10),
			(104, 2, 'done',     '2026-02-01 08:00:00', 10),
			(105, NULL, 'done',  '2026-02-01 08:00:00', 10),
			(106, 4, 'done',     '2026-03-01 08:00:00', 11),
			(107, 4, 'assigned', '2026-03-02 08:00:00', 10);
	`)

	// Completing the second delivery of order 1 must leave the first date in
	// place: the value is re-derived from all of the order's done customer
	// transfers, not stamped with the transfer that just finished.
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 101); err != nil {
		t.Fatalf("recompute order 1 from the later transfer: %v", err)
	}
	assertEffectiveDate(t, txPool, 1, "2026-01-01 08:00:00")

	// Completing order 2's single customer delivery sets its own date.
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 104); err != nil {
		t.Fatalf("recompute order 2: %v", err)
	}
	assertEffectiveDate(t, txPool, 2, "2026-02-01 08:00:00")
	// Order 1 is untouched by order 2's recompute: still the earliest date.
	assertEffectiveDate(t, txPool, 1, "2026-01-01 08:00:00")

	// Order 4 has only a done transfer to an internal location and an assigned
	// transfer to a customer, so neither qualifies and its value stays unset.
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 106); err != nil {
		t.Fatalf("recompute order 4 from its internal transfer: %v", err)
	}
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 107); err != nil {
		t.Fatalf("recompute order 4 from its assigned transfer: %v", err)
	}
	assertEffectiveDateUnset(t, txPool, 4)

	// Completing a transfer whose order already carries the earliest date
	// leaves it unchanged.
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 100); err != nil {
		t.Fatalf("recompute order 1 from the earliest transfer: %v", err)
	}
	assertEffectiveDate(t, txPool, 1, "2026-01-01 08:00:00")

	// A transfer with no sale order is a no-op; the untouched order stays
	// unset.
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 105); err != nil {
		t.Fatalf("recompute for a transfer with no sale order: %v", err)
	}
	assertEffectiveDateUnset(t, txPool, 3)

	// An invoice already linked to order 1 through
	// sale_order_line_invoice_rel picks up the order's effective_date when the
	// order is recomputed, and an invoice with no linked order line keeps its
	// manual value (APP-ACC-001m). Only draft moves move: a posted invoice
	// linked the same way stays unset, matching the pinned reference where the
	// posted-move write protection blocks the recompute (APP-ACC-001n).
	invoicedExec(t, txPool, `INSERT INTO sale_order_line (id, order_id) VALUES (200, 1)`)
	invoicedExec(t, txPool, `INSERT INTO account_move (id, state) VALUES (900, 'draft'), (901, 'draft'), (902, 'posted')`)
	invoicedExec(t, txPool, `INSERT INTO account_move_line (id, move_id) VALUES (9000, 900), (9001, 901), (9002, 902)`)
	invoicedExec(t, txPool, `INSERT INTO sale_order_line_invoice_rel (invoice_line_id, order_line_id) VALUES (9000, 200), (9002, 200)`)
	if err := recomputeSaleOrderEffectiveDate(ctx, txPool, 101); err != nil {
		t.Fatalf("recompute order 1 with a linked invoice: %v", err)
	}
	assertMoveDeliveryDate(t, txPool, 900, "2026-01-01")
	assertMoveDeliveryDate(t, txPool, 901, "")
	assertMoveDeliveryDate(t, txPool, 902, "")
}

func assertMoveDeliveryDate(t *testing.T, pool *db.Pool, moveID int64, want string) {
	t.Helper()
	var got *time.Time
	if err := pool.QueryRow(context.Background(),
		`SELECT delivery_date FROM account_move WHERE id = $1`, moveID).Scan(&got); err != nil {
		t.Fatalf("read delivery_date of account_move %d: %v", moveID, err)
	}
	if want == "" {
		if got != nil {
			t.Errorf("account_move %d delivery_date = %s, want unset", moveID, got.Format("2006-01-02"))
		}
		return
	}
	if got == nil {
		t.Fatalf("account_move %d delivery_date is unset, want %s", moveID, want)
	}
	if got.Format("2006-01-02") != want {
		t.Errorf("account_move %d delivery_date = %s, want %s", moveID, got.Format("2006-01-02"), want)
	}
}

func assertEffectiveDate(t *testing.T, pool *db.Pool, orderID int64, want string) {
	t.Helper()
	var got *time.Time
	if err := pool.QueryRow(context.Background(),
		`SELECT effective_date FROM sale_order WHERE id = $1`, orderID).Scan(&got); err != nil {
		t.Fatalf("read effective_date of sale order %d: %v", orderID, err)
	}
	if got == nil {
		t.Fatalf("sale order %d effective_date is unset, want %s", orderID, want)
	}
	if !got.Equal(mustTimestamp(t, want)) {
		t.Errorf("sale order %d effective_date = %s, want %s", orderID, got.Format("2006-01-02 15:04:05"), want)
	}
}

func assertEffectiveDateUnset(t *testing.T, pool *db.Pool, orderID int64) {
	t.Helper()
	var got *time.Time
	if err := pool.QueryRow(context.Background(),
		`SELECT effective_date FROM sale_order WHERE id = $1`, orderID).Scan(&got); err != nil {
		t.Fatalf("read effective_date of sale order %d: %v", orderID, err)
	}
	if got != nil {
		t.Errorf("sale order %d effective_date = %s, want unset", orderID, got.Format("2006-01-02 15:04:05"))
	}
}

func mustTimestamp(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil {
		t.Fatalf("parse timestamp %q: %v", value, err)
	}
	return parsed
}
