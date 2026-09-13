package sales

import (
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

// The pinned Odoo 18 reference names new sale orders S<5 zero-padded digits>
// (ir.sequence "Sales Order", code sale.order, prefix "S", padding 5). godo
// used SO. Migration 000006 changes both the sale_order BEFORE INSERT trigger
// and the seeded ir.sequence row; TestSaleLifecycleDifferential now requires
// the two systems to agree on the form, so a regression here would reintroduce
// the recorded divergence.

// referenceSaleOrderNameForm is the form the reference produces: one letter
// and five zero-padded digits. godo must match it exactly.
var referenceSaleOrderNameForm = regexp.MustCompile(`^S[0-9]{5}$`)

func TestSaleOrderSequencePrefixMatchesReference(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	// A clean sale_order table with no trigger, as createTables builds it.
	createTables(t, pool)

	// Everything below runs in one transaction that is rolled back: the test
	// replaces the shared test database's trigger function and its sale.order
	// ir.sequence row, which other packages read.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	if _, err := tx.Exec(ctx, `CREATE SEQUENCE IF NOT EXISTS sale_order_seq START 1`); err != nil {
		t.Fatalf("create sale_order_seq: %v", err)
	}

	// Reproduce the pre-migration godo trigger, which prepends SO.
	if _, err := tx.Exec(ctx, `
		CREATE OR REPLACE FUNCTION generate_sale_order_name()
		RETURNS TRIGGER AS $fn$
		BEGIN
			IF NEW.name IS NULL OR NEW.name = '' THEN
				NEW.name := 'SO' || LPAD(nextval('sale_order_seq')::TEXT, 5, '0');
			END IF;
			RETURN NEW;
		END;
		$fn$ LANGUAGE plpgsql;

		DROP TRIGGER IF EXISTS trigger_sale_order_name ON sale_order;
		CREATE TRIGGER trigger_sale_order_name
			BEFORE INSERT ON sale_order
			FOR EACH ROW
			EXECUTE FUNCTION generate_sale_order_name();
	`); err != nil {
		t.Fatalf("install pre-migration trigger: %v", err)
	}

	// An order that already exists must keep the name it has.
	var existingID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO sale_order (name) VALUES ('SO00007') RETURNING id`).Scan(&existingID); err != nil {
		t.Fatalf("insert existing order: %v", err)
	}

	// The seeded row the reference resolves by code "sale.order", in its
	// historical SO form.
	if _, err := tx.Exec(ctx, `DELETE FROM ir_sequence WHERE code = 'sale.order'`); err != nil {
		t.Fatalf("clear sale.order sequence row: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, use_date_range, active)
		VALUES ('Sale Order', 'sale.order', 'SO', '', 5, 1, 1, FALSE, TRUE)`); err != nil {
		t.Fatalf("seed sale.order sequence row: %v", err)
	}

	var sql []byte
	sql, err = os.ReadFile("migrations/000006_sale_order_sequence_prefix.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	// A new order is named S<5 digits>.
	var generated string
	if err := tx.QueryRow(ctx,
		`INSERT INTO sale_order (name) VALUES (NULL) RETURNING name`).Scan(&generated); err != nil {
		t.Fatalf("insert new order: %v", err)
	}
	if !referenceSaleOrderNameForm.MatchString(generated) {
		t.Errorf("new order name = %q, want form %s", generated, referenceSaleOrderNameForm)
	}

	// The pre-existing order is untouched.
	var kept string
	if err := tx.QueryRow(ctx,
		`SELECT name FROM sale_order WHERE id = $1`, existingID).Scan(&kept); err != nil {
		t.Fatalf("read existing order: %v", err)
	}
	if kept != "SO00007" {
		t.Errorf("existing order name = %q, want %q (existing orders must keep their names)", kept, "SO00007")
	}

	// The seeded sequence row now agrees with the trigger.
	var prefix string
	if err := tx.QueryRow(ctx,
		`SELECT prefix FROM ir_sequence WHERE code = 'sale.order'`).Scan(&prefix); err != nil {
		t.Fatalf("read sale.order sequence prefix: %v", err)
	}
	if prefix != "S" {
		t.Errorf("ir.sequence sale.order prefix = %q, want %q", prefix, "S")
	}
}
