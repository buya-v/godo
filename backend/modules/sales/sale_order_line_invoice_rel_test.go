package sales

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleOrderLineInvoiceRelMigration applies migration 000009, which adds the
// sale_order_line_invoice_rel junction behind account.move.line.sale_line_ids /
// sale.order.line.invoice_lines (APP-SALE-001), then the down migration. The
// parent tables the foreign keys need are created in a throwaway schema inside
// a transaction that rolls back, so the shared test database and its module
// tables are untouched.
func TestSaleOrderLineInvoiceRelMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("solinvrel_%d", time.Now().UnixNano())
	relExec(t, txPool, `CREATE SCHEMA `+schema)
	relExec(t, txPool, `SET LOCAL search_path TO `+schema)
	relExec(t, txPool, `
		CREATE TABLE account_move_line (id bigint PRIMARY KEY);
		CREATE TABLE sale_order_line (id bigint PRIMARY KEY);
	`)

	hasTable := func() bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = 'sale_order_line_invoice_rel')`, schema).Scan(&exists); err != nil {
			t.Fatalf("check junction table: %v", err)
		}
		return exists
	}

	if hasTable() {
		t.Fatal("sale_order_line_invoice_rel exists before the migration")
	}

	up, err := os.ReadFile("migrations/000009_sale_order_line_invoice_rel.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	if !hasTable() {
		t.Fatal("sale_order_line_invoice_rel missing after the up migration")
	}

	var columns []string
	rows, err := tx.Query(ctx,
		`SELECT column_name FROM information_schema.columns
		 WHERE table_schema = $1 AND table_name = 'sale_order_line_invoice_rel'
		 ORDER BY column_name`, schema)
	if err != nil {
		t.Fatalf("read junction columns: %v", err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan junction column: %v", err)
		}
		columns = append(columns, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("read junction columns: %v", err)
	}
	// The reference's account.move.line.sale_line_ids puts the invoice line
	// first and the order line second; the read query depends on that order.
	if len(columns) != 2 || columns[0] != "invoice_line_id" || columns[1] != "order_line_id" {
		t.Fatalf("junction columns = %v, want [invoice_line_id order_line_id]", columns)
	}

	// A link round-trips, and the foreign keys reject an unknown parent.
	relExec(t, txPool, `INSERT INTO account_move_line (id) VALUES (11)`)
	relExec(t, txPool, `INSERT INTO sale_order_line (id) VALUES (22)`)
	relExec(t, txPool, `INSERT INTO sale_order_line_invoice_rel (invoice_line_id, order_line_id) VALUES (11, 22)`)
	var linked int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM sale_order_line_invoice_rel WHERE invoice_line_id = 11 AND order_line_id = 22`).Scan(&linked); err != nil {
		t.Fatalf("read link: %v", err)
	}
	if linked != 1 {
		t.Fatalf("link rows = %d, want 1", linked)
	}
	// A failed insert aborts the whole transaction, so localise it to a
	// savepoint and roll back to it before applying the down migration.
	relExec(t, txPool, `SAVEPOINT fkcheck`)
	if _, err := tx.Exec(ctx,
		`INSERT INTO sale_order_line_invoice_rel (invoice_line_id, order_line_id) VALUES (999, 22)`); err == nil {
		t.Error("insert with an unknown account_move_line succeeded, want a foreign-key error")
	}
	relExec(t, txPool, `ROLLBACK TO SAVEPOINT fkcheck`)

	down, err := os.ReadFile("migrations/000009_sale_order_line_invoice_rel.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	if hasTable() {
		t.Error("sale_order_line_invoice_rel still present after the down migration")
	}
}

func relExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
