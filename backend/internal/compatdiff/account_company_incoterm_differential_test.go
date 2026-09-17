package compatdiff

import (
	"context"
	"testing"
	"time"
)

// TestAccountCompanyIncotermDifferential pins APP-ACC-001h: res.company carries
// the company-level default Incoterm the reference stores, and a new invoice
// and a new order default it from the company.
//
// Measured read-only on the pinned reference (godo_ref_apps):
//   - res.company.incoterm_id is a stored many2one to account.incoterms labelled
//     "Default incoterm" (store=true, required=false, relation=account.incoterms).
//     res.config.settings.incoterm_id is a related, non-stored view of it; godo
//     has no res.config.settings model, so only the company field is compared.
//   - The reference's own company has no incoterm set, and its raw default_get
//     returns no incoterm for a new account.move or sale.order. Its invoice
//     default comes from account.move._compute_incoterm, a stored compute that
//     copies company_id.incoterm_id onto a move whose move_type starts with
//     'out_'. sale.order.incoterm has no company default in Odoo 18.
//
// The company value cannot be set on the reference: this run must never change
// a reference setting/company, so the comparison below runs with the company
// default unset the same way on both sides, exactly as the reference has it
// today. godo's set-value hook is exercised with a real company default by
// TestAccountMoveCompanyIncotermDefault in modules/accounting instead, so this
// differential never has to mutate the shared reference.
func TestAccountCompanyIncotermDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s: %v", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("reference database %q is not reachable: %v", refDB, err)
	}

	// The field surface must match: type, relation, label and store.
	gFields := h.bankStatementFieldSurface(t, "godo", "res.company")
	oFields := h.bankStatementFieldSurface(t, "reference", "res.company")
	gField, gOK := gFields["incoterm_id"]
	oField, oOK := oFields["incoterm_id"]
	if !gOK || !oOK {
		t.Fatalf("res.company.incoterm_id fields_get: godo present=%v, reference present=%v, want present on both", gOK, oOK)
	}
	if got := bankStatementFieldType(gField); got != "many2one" {
		t.Errorf("godo res.company.incoterm_id type = %q, want many2one", got)
	}
	if got := bankStatementFieldType(oField); got != "many2one" {
		t.Errorf("reference res.company.incoterm_id type = %q, want many2one", got)
	}
	if got := incotermWiringFieldRelation(gField); got != "account.incoterms" {
		t.Errorf("godo res.company.incoterm_id relation = %q, want account.incoterms", got)
	}
	if got := incotermWiringFieldRelation(oField); got != "account.incoterms" {
		t.Errorf("reference res.company.incoterm_id relation = %q, want account.incoterms", got)
	}
	if got := bankStatementFieldString(gField); got != "Default incoterm" {
		t.Errorf("godo res.company.incoterm_id label = %q, want %q", got, "Default incoterm")
	}
	if got := bankStatementFieldString(oField); got != "Default incoterm" {
		t.Errorf("reference res.company.incoterm_id label = %q, want %q", got, "Default incoterm")
	}
	if got := incotermWiringFieldStore(gField); !got {
		t.Error("godo res.company.incoterm_id is not stored")
	}
	if got := incotermWiringFieldStore(oField); !got {
		t.Error("reference res.company.incoterm_id is not stored")
	}
	h.logBankStatementFieldDifference(t, "res.company", gFields, oFields)

	// Read the company value on each side. Both must be unset: the reference's
	// company must not be changed, and godo is compared against its existing
	// value.
	companyIncoterm := func(side string) int64 {
		t.Helper()
		ids := h.searchIDsModel(t, side, "res.company", []interface{}{})
		if len(ids) == 0 {
			t.Fatalf("%s has no res.company row", side)
		}
		record := h.readModelRPC(t, side, "res.company", ids[0], []interface{}{"incoterm_id"})
		return m2oIDOrZero(record["incoterm_id"])
	}
	gCompanyIncoterm := companyIncoterm("godo")
	oCompanyIncoterm := companyIncoterm("reference")
	t.Logf("APP-ACC-001h company incoterm: godo=%d reference=%d (the reference must not be changed, so both are unset)", gCompanyIncoterm, oCompanyIncoterm)
	if gCompanyIncoterm != 0 || oCompanyIncoterm != 0 {
		t.Fatalf("company incoterm must be unset on both sides for this comparison, got godo=%d reference=%d; do not set it", gCompanyIncoterm, oCompanyIncoterm)
	}

	// default_get of a new outbound invoice and a new sale.order. With the
	// company default unset, neither side may invent an incoterm.
	assertNoIncotermDefault := func(side, model, field string, args []interface{}, context map[string]interface{}) {
		t.Helper()
		result := h.callModelRPCContext(t, side, model, "default_get", args, context)
		defaults, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s %s default_get returned %#v, want an object", side, model, result)
		}
		if value, present := defaults[field]; present && m2oIDOrZero(value) != 0 {
			t.Errorf("%s %s default_get returned %s=%v with the company default unset; want no incoterm", side, model, field, value)
		}
	}
	assertNoIncotermDefault("godo", "account.move", "invoice_incoterm_id",
		[]interface{}{[]interface{}{"invoice_incoterm_id"}},
		map[string]interface{}{"default_move_type": "out_invoice"})
	assertNoIncotermDefault("reference", "account.move", "invoice_incoterm_id",
		[]interface{}{[]interface{}{"invoice_incoterm_id"}},
		map[string]interface{}{"default_move_type": "out_invoice"})
	assertNoIncotermDefault("godo", "sale.order", "incoterm",
		[]interface{}{[]interface{}{"incoterm"}}, nil)
	assertNoIncotermDefault("reference", "sale.order", "incoterm",
		[]interface{}{[]interface{}{"incoterm"}}, nil)
}
