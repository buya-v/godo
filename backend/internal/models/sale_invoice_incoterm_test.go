package models

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestLoadSaleOrderForInvoiceIncoterm pins APP-ACC-001i's load step against
// real SQL. The reference's sale_stock sale.order._prepare_invoice copies the
// order's incoterm onto the invoice it prepares, so the invoice preparation has
// to see it; the pre-slice SELECT read only name, state, partner_id and
// company_id, which left the order's incoterm_id unloaded and the invoice
// without it. A row with no incoterm reads 0, which the caller treats as
// "leave the field to account.move's company default". The tables live in a
// throwaway Postgres schema created inside a transaction that rolls back, so
// the shared test database and its module tables are untouched.
func TestLoadSaleOrderForInvoiceIncoterm(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("incoterm_load_%d", time.Now().UnixNano())
	invoicedExec(t, txPool, `CREATE SCHEMA `+schema)
	invoicedExec(t, txPool, `SET LOCAL search_path TO `+schema)
	invoicedExec(t, txPool, `
		CREATE TABLE sale_order (
			id bigint PRIMARY KEY,
			name text,
			state text,
			partner_id bigint,
			company_id bigint,
			incoterm_id bigint
		);
		INSERT INTO sale_order (id, name, state, partner_id, company_id, incoterm_id) VALUES
			(1, 'S00001', 'sale', 7, 3, 4),
			(2, 'S00002', 'sale', 8, 3, NULL);
	`)

	withIncoterm, err := loadSaleOrderForInvoice(ctx, txPool, 1)
	if err != nil {
		t.Fatalf("load order 1: %v", err)
	}
	if withIncoterm.incotermID != 4 {
		t.Errorf("order 1 incotermID = %d, want 4 (the order's own pointer)", withIncoterm.incotermID)
	}
	if withIncoterm.name != "S00001" || withIncoterm.state != "sale" ||
		withIncoterm.partnerID != 7 || withIncoterm.companyID != 3 {
		t.Errorf("order 1 loaded as %+v, want the pre-existing name/state/partner/company fields unchanged", withIncoterm)
	}

	withoutIncoterm, err := loadSaleOrderForInvoice(ctx, txPool, 2)
	if err != nil {
		t.Fatalf("load order 2: %v", err)
	}
	if withoutIncoterm.incotermID != 0 {
		t.Errorf("order 2 incotermID = %d, want 0 for an order with no incoterm", withoutIncoterm.incotermID)
	}
}
