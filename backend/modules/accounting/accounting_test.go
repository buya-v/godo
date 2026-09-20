package accounting_test

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"

	// Import the accounting package to ensure its init() registers models.
	_ "github.com/buya-v/godo/modules/accounting"
)

// TestAnnotatedSelectionFields pins the shared accounting selection fields to
// the pinned reference's own fields_get options and proves each now rejects a
// value outside that list, while still accepting every value inside it.
func TestAnnotatedSelectionFields(t *testing.T) {
	testutil.AssertSelectionValues(t, "account.journal", "type", []testutil.SelectionOption{
		{Value: "sale", Label: "Sales"},
		{Value: "purchase", Label: "Purchase"},
		{Value: "cash", Label: "Cash"},
		{Value: "bank", Label: "Bank"},
		{Value: "credit", Label: "Credit Card"},
		{Value: "general", Label: "Miscellaneous"},
	})
	testutil.AssertSelectionValues(t, "account.move", "move_type", []testutil.SelectionOption{
		{Value: "entry", Label: "Journal Entry"},
		{Value: "out_invoice", Label: "Customer Invoice"},
		{Value: "out_refund", Label: "Customer Credit Note"},
		{Value: "in_invoice", Label: "Vendor Bill"},
		{Value: "in_refund", Label: "Vendor Credit Note"},
		{Value: "out_receipt", Label: "Sales Receipt"},
		{Value: "in_receipt", Label: "Purchase Receipt"},
	})
}

func TestAccountingModelsRegistration(t *testing.T) {
	reg := registry.GetRegistry()

	cases := []struct {
		model string
		table string
	}{
		{"account.account", "account_account"},
		{"account.journal", "account_journal"},
		{"account.move", "account_move"},
		{"account.move.line", "account_move_line"},
		{"account.payment", "account_payment"},
		{"account.payment.method", "account_payment_method"},
		{"account.bank.statement", "account_bank_statement"},
		{"account.bank.statement.line", "account_bank_statement_line"},
		{"account.payment.term", "account_payment_term"},
		{"account.payment.term.line", "account_payment_term_line"},
		{"account.incoterms", "account_incoterms"},
	}

	for _, tc := range cases {
		model, ok := reg.Get(tc.model)
		if !ok {
			t.Errorf("model %q was not found in the registry", tc.model)
			continue
		}
		if model.Table() != tc.table {
			t.Errorf("model %q has table %q, want %q", tc.model, model.Table(), tc.table)
		}
	}
}

func TestAccountingRequiredFields(t *testing.T) {
	reg := registry.GetRegistry()

	// account.account requires code and name for the chart-of-accounts create flow.
	account, ok := reg.Get("account.account")
	if !ok {
		t.Fatal("account.account not registered")
	}
	for _, field := range []string{"code", "name"} {
		f, ok := account.Fields()[field]
		if !ok {
			t.Errorf("account.account missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("account.account field %q should be required", field)
		}
		if f.Type() != "char" {
			t.Errorf("account.account field %q should be char, got %q", field, f.Type())
		}
	}

	// account.journal requires name, code, and type.
	journal, ok := reg.Get("account.journal")
	if !ok {
		t.Fatal("account.journal not registered")
	}
	for _, field := range []string{"name", "code", "type"} {
		f, ok := journal.Fields()[field]
		if !ok {
			t.Errorf("account.journal missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("account.journal field %q should be required", field)
		}
	}

	// account.move requires name, date, and journal_id (many2one).
	move, ok := reg.Get("account.move")
	if !ok {
		t.Fatal("account.move not registered")
	}
	for _, field := range []string{"name", "date", "journal_id"} {
		f, ok := move.Fields()[field]
		if !ok {
			t.Errorf("account.move missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("account.move field %q should be required", field)
		}
	}
	if f, ok := move.Fields()["journal_id"]; ok && f.Type() != "many2one" {
		t.Errorf("account.move field %q should be many2one, got %q", "journal_id", f.Type())
	}

	// account.move.line requires move_id and account_id (both many2one).
	line, ok := reg.Get("account.move.line")
	if !ok {
		t.Fatal("account.move.line not registered")
	}
	for _, field := range []string{"move_id", "account_id"} {
		f, ok := line.Fields()[field]
		if !ok {
			t.Errorf("account.move.line missing field %q", field)
			continue
		}
		if !f.Required() {
			t.Errorf("account.move.line field %q should be required", field)
		}
		if f.Type() != "many2one" {
			t.Errorf("account.move.line field %q should be many2one, got %q", field, f.Type())
		}
	}
}

// TestAccountAccountTypeSurface pins APP-ACC-001t: Odoo 18 replaced
// account.account's user_type_id/internal_type and the account.account.type
// model with the account_type stored selection, so godo must offer exactly that
// surface and nothing else.
func TestAccountAccountTypeSurface(t *testing.T) {
	reg := registry.GetRegistry()

	if _, ok := reg.Get("account.account.type"); ok {
		t.Error("account.account.type is still registered; Odoo 18 removed it")
	}

	account, ok := reg.Get("account.account")
	if !ok {
		t.Fatal("account.account not registered")
	}
	for _, dead := range []string{"user_type_id", "internal_type"} {
		if _, ok := account.Fields()[dead]; ok {
			t.Errorf("account.account still declares removed field %q", dead)
		}
	}
	field, ok := account.Fields()["account_type"]
	if !ok {
		t.Fatal("account.account missing account_type")
	}
	if field.Type() != "selection" {
		t.Errorf("account.account.account_type should be selection, got %q", field.Type())
	}
	if got := len(field.Selection()); got != 18 {
		t.Errorf("account.account.account_type has %d values, want the reference's 18", got)
	}
	for _, value := range []string{"asset_receivable", "liability_payable", "income", "off_balance"} {
		if !field.IsValidSelectionValue(value) {
			t.Errorf("account.account.account_type is missing reference value %q", value)
		}
	}
	for _, gone := range []string{"current_assets", "receivable", "payable", "liquidity"} {
		if field.IsValidSelectionValue(gone) {
			t.Errorf("account.account.account_type still accepts godo's old %q", gone)
		}
	}
}
