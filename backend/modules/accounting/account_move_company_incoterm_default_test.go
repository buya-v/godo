package accounting

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

// TestAccountMoveCompanyIncotermDefault exercises the APP-ACC-001h company
// default against a real database: the value the reference's account.move
// _compute_incoterm copies from res.company.incoterm_id onto an outbound
// invoice. It runs in a throwaway schema inside a transaction that rolls back,
// so the shared test database is untouched.
//
// The company default cannot be exercised through the reference (this run must
// not change a reference company), so the set-value behaviour is pinned here
// and the compatdiff differential compares the unset state that the reference
// actually has today.
func TestAccountMoveCompanyIncotermDefault(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("acctmoveincotermdefault_%d", time.Now().UnixNano())
	exec := func(sql string, args ...interface{}) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("exec %q: %v", sql, err)
		}
	}
	exec(`CREATE SCHEMA ` + schema)
	exec(`SET LOCAL search_path TO ` + schema)
	exec(`CREATE TABLE res_company (id serial PRIMARY KEY, incoterm_id integer)`)
	exec(`CREATE TABLE account_incoterms (id serial PRIMARY KEY, code varchar(255))`)

	var incotermID int64
	if err := tx.QueryRow(ctx, `INSERT INTO account_incoterms (code) VALUES ('FOB') RETURNING id`).Scan(&incotermID); err != nil {
		t.Fatalf("insert incoterm: %v", err)
	}
	exec(`INSERT INTO res_company (incoterm_id) VALUES ($1)`, incotermID)

	outbound := map[string]interface{}{"context": map[string]interface{}{"default_move_type": "out_invoice"}}

	got := accountMoveCompanyIncotermDefault(ctx, txPool, []string{"invoice_incoterm_id"}, outbound)
	if value, ok := int64Value(got["invoice_incoterm_id"]); !ok || value != incotermID {
		t.Errorf("default_get invoice_incoterm_id = %v, want the company default %d", got, incotermID)
	}

	for name, kwargs := range map[string]map[string]interface{}{
		"entry move":      {"context": map[string]interface{}{"default_move_type": "entry"}},
		"inbound invoice": {"context": map[string]interface{}{"default_move_type": "in_invoice"}},
		"no move type":    nil,
	} {
		if defaulted := accountMoveCompanyIncotermDefault(ctx, txPool, []string{"invoice_incoterm_id"}, kwargs); defaulted != nil {
			t.Errorf("%s: default_get returned %v, want no incoterm (only outbound moves inherit it)", name, defaulted)
		}
	}
	if defaulted := accountMoveCompanyIncotermDefault(ctx, txPool, []string{"move_type"}, outbound); defaulted != nil {
		t.Errorf("default_get for an unrequested field returned %v, want nil", defaulted)
	}

	// create fills the company default only when the client omitted it and only
	// for an outbound move.
	values := map[string]interface{}{"move_type": "out_invoice"}
	if err := defaultAccountMoveIncotermValues(ctx, txPool, nil, values); err != nil {
		t.Fatalf("create default: %v", err)
	}
	if value, ok := int64Value(values["invoice_incoterm_id"]); !ok || value != incotermID {
		t.Errorf("create invoice_incoterm_id = %v, want the company default %d", values["invoice_incoterm_id"], incotermID)
	}

	values = map[string]interface{}{"move_type": "out_invoice", "invoice_incoterm_id": int64(12345)}
	if err := defaultAccountMoveIncotermValues(ctx, txPool, nil, values); err != nil {
		t.Fatalf("create default with explicit value: %v", err)
	}
	if value, _ := int64Value(values["invoice_incoterm_id"]); value != 12345 {
		t.Errorf("create overwrote an explicit invoice_incoterm_id with %v; want 12345", values["invoice_incoterm_id"])
	}

	values = map[string]interface{}{"move_type": "in_invoice"}
	if err := defaultAccountMoveIncotermValues(ctx, txPool, nil, values); err != nil {
		t.Fatalf("create default for an inbound move: %v", err)
	}
	if _, set := values["invoice_incoterm_id"]; set {
		t.Errorf("create gave an inbound move invoice_incoterm_id=%v; want none", values["invoice_incoterm_id"])
	}

	// A company with no default stays silent instead of returning 0.
	exec(`UPDATE res_company SET incoterm_id = NULL`)
	if defaulted := accountMoveCompanyIncotermDefault(ctx, txPool, []string{"invoice_incoterm_id"}, outbound); defaulted != nil {
		t.Errorf("default_get returned %v for a company without a default, want nil", defaulted)
	}
}
