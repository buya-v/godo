package report

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"
)

// registerInvoiceReportModels registers the res.partner / account.move /
// account.move.line trio the invoice template reads. It is a fresh registry
// rather than the process-wide one so the test does not depend on which
// modules a given test binary happens to blank-import; the field names and the
// line_ids relation are the ones modules/accounting registers, and account.move
// deliberately does NOT register id because accounting does not either -- an
// id field in the test registry would hide the read bug this test guards.
func registerInvoiceReportModels(t *testing.T, reg *registry.Registry) {
	t.Helper()

	partnerFields := map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
	}
	if !reg.Exists("res.partner") {
		if err := reg.Register(registry.NewModel("res.partner", "res_partner", "Partner", "", partnerFields)); err != nil {
			t.Fatalf("register res.partner: %v", err)
		}
	}

	moveFields := map[string]*registry.Field{
		"name":           registry.NewField("name", "char", "Number", true, false, false, "", "", "", "", nil),
		"partner_id":     registry.NewField("partner_id", "many2one", "Customer", false, false, false, "res.partner", "", "", "", nil),
		"invoice_date":   registry.NewField("invoice_date", "date", "Invoice Date", false, false, false, "", "", "", "", nil),
		"amount_untaxed": registry.NewField("amount_untaxed", "float", "Untaxed Amount", false, false, false, "", "", "", "", nil),
		"amount_total":   registry.NewField("amount_total", "float", "Total", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "account.move.line", "", "", "", nil).
			SetRelationField("move_id"),
	}
	if err := reg.Register(registry.NewModel("account.move", "account_move", "Journal Entry", "", moveFields)); err != nil {
		t.Fatalf("register account.move: %v", err)
	}

	lineFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"move_id":        registry.NewField("move_id", "many2one", "Journal Entry", false, false, false, "account.move", "", "", "", nil),
		"name":           registry.NewField("name", "char", "Description", false, false, false, "", "", "", "", nil),
		"quantity":       registry.NewField("quantity", "float", "Quantity", false, false, false, "", "", "", "", nil),
		"price_unit":     registry.NewField("price_unit", "float", "Unit Price", false, false, false, "", "", "", "", nil),
		"discount":       registry.NewField("discount", "float", "Discount", false, false, false, "", "", "", "", nil),
		"price_subtotal": registry.NewField("price_subtotal", "float", "Subtotal", false, false, false, "", "", "", "", nil),
		"price_total":    registry.NewField("price_total", "float", "Total", false, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("account.move.line", "account_move_line", "Journal Item", "", lineFields)); err != nil {
		t.Fatalf("register account.move.line: %v", err)
	}
}

// TestInvoiceHTMLReportRendersLinesAndTotals renders the account.report_invoice
// action shipped by accounting migration 000013 against a two-line invoice and
// asserts the values the template is meant to surface. It exercises the fact
// the template relies on: operations.Read is called with no field list, so
// line_ids arrives as the child table's columns and the template can range
// over it. The report row and invoice tables are created inside a transaction
// that rolls back, so the shared test database is left untouched.
func TestInvoiceHTMLReportRendersLinesAndTotals(t *testing.T) {
	pool, reg := setupReportTestDB(t)
	registerInvoiceReportModels(t, reg)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)
	engine := NewReportEngine(txPool, reg)

	// A throwaway schema keeps the scratch invoice tables away from any
	// account_move the test database may gain when the module is installed;
	// public is still on the path so ir_actions_report resolves.
	schema := fmt.Sprintf("invoice_report_%d", time.Now().UnixNano())
	if _, err := tx.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+schema+", public"); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	seed := `
		CREATE TABLE res_partner (
			id integer PRIMARY KEY,
			name text
		);
		CREATE TABLE account_move (
			id bigint PRIMARY KEY,
			name text,
			partner_id integer,
			invoice_date date,
			amount_untaxed numeric(15,2),
			amount_total numeric(15,2)
		);
		CREATE TABLE account_move_line (
			id bigint PRIMARY KEY,
			move_id bigint,
			name text,
			quantity numeric(15,4),
			price_unit numeric(15,2),
			discount numeric(15,2),
			price_subtotal numeric(15,2),
			price_total numeric(15,2)
		);
		INSERT INTO res_partner (id, name) VALUES (424242, 'ZQ7 Invoice Customer');
		INSERT INTO account_move (id, name, partner_id, invoice_date, amount_untaxed, amount_total)
		VALUES (1, 'INV/2026/0001', 424242, DATE '2026-01-15', 53.00, 53.00);
		INSERT INTO account_move_line
			(id, move_id, name, quantity, price_unit, discount, price_subtotal, price_total)
		VALUES
			(11, 1, 'ZQ7 Consulting Services', 2, 10.50, 0, 21.00, 21.00),
			(12, 1, 'ZQ7 Server Hosting', 4, 8.00, 0, 32.00, 32.00);
	`
	if _, err := tx.Exec(ctx, seed); err != nil {
		t.Fatalf("seed invoice: %v", err)
	}

	// Ship the report row by running the migrations accounting actually
	// installs, so the rendered template (including the customer-name rewrite)
	// is the shipped one rather than a copy pasted into the test.
	for _, name := range []string{
		"000013_account_report_invoice.up.sql",
		"000014_account_report_invoice_customer_name.up.sql",
	} {
		migration, err := os.ReadFile("../../modules/accounting/migrations/" + name)
		if err != nil {
			t.Fatalf("read invoice report migration %s: %v", name, err)
		}
		if _, err := tx.Exec(ctx, string(migration)); err != nil {
			t.Fatalf("apply invoice report migration %s: %v", name, err)
		}
	}

	var reportID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM ir_actions_report WHERE report_name = 'account.report_invoice'
	`).Scan(&reportID); err != nil {
		t.Fatalf("select invoice report action: %v", err)
	}

	result, err := engine.Generate(ctx, reportID, []int64{1})
	if err != nil {
		t.Fatalf("engine.Generate(html invoice) failed: %v", err)
	}
	if result.ContentType != "text/html; charset=utf-8" {
		t.Errorf("ContentType = %q, want %q", result.ContentType, "text/html; charset=utf-8")
	}

	out := string(result.Content)
	want := []string{
		"Invoice INV/2026/0001",          // invoice number
		"Customer: ZQ7 Invoice Customer", // customer display name (partner_id)
		"2026-01-15",                     // invoice_date
		"ZQ7 Consulting Services",        // line 1 description
		"ZQ7 Server Hosting",             // line 2 description
		"<td>ZQ7 Consulting Services</td>",
		"<td>ZQ7 Server Hosting</td>",
		">2</td>",        // line 1 quantity
		">10.5</td>",     // line 1 unit price
		">21</td>",       // line 1 amount
		">4</td>",        // line 2 quantity
		">8</td>",        // line 2 unit price
		">32</td>",       // line 2 amount
		">0</td>",        // discount
		"Untaxed amount", // untaxed amount label
		">53</td>",       // untaxed amount and total
	}
	for _, fragment := range want {
		if !strings.Contains(out, fragment) {
			t.Errorf("rendered invoice report missing %q\n--- output ---\n%s", fragment, out)
		}
	}
	// The raw id must not leak once the display name resolves.
	if strings.Contains(out, "Customer: 424242") {
		t.Errorf("rendered invoice report still prints the raw partner id\n--- output ---\n%s", out)
	}
	// A line table with no rows renders the header and totals but no product
	// row; count the actual product cells so the test fails when line_ids
	// comes back empty rather than merely non-matching a substring.
	if n := strings.Count(out, "<td>ZQ7 "); n != 2 {
		t.Errorf("rendered %d product line rows, want 2\n--- output ---\n%s", n, out)
	}
}
