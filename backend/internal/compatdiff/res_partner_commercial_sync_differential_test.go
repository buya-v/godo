package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential coverage for ORM-007's res.partner commercial-field leg: a
// contact's `vat` and `company_registry` are delegated to its commercial
// partner -- the nearest is_company ancestor -- whereas godo used to keep them
// as independent plain columns.
//
// The pinned reference implements this in res_partner.py through
// _commercial_fields() / _commercial_sync_from_company() /
// _commercial_sync_to_children(), driven by res.partner._fields_sync() after
// create() and write(). The behaviours pinned here are:
//
//  1. creating a contact with parent_id copies vat and company_registry from
//     its company;
//  2. writing vat or company_registry on the company propagates the written
//     value to its contact descendants;
//  3. re-parenting a contact copies both fields from the new commercial
//     partner, overwriting whatever the contact held before.
//
// The reference's _commercial_fields() also lists `industry_id`, which it
// syncs the same way but godo does not register at all; live probing against
// the pinned reference confirmed a child inherits its company's industry_id.
// That gap is recorded in MATRIX.md -- the field is absent from godo's
// registry, so it cannot take part in this fixture.
//
// Every record carries a ZQ7 prefix and is removed from both systems at the
// end, contacts before their companies.
func TestResPartnerCommercialFieldsSyncDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping commercial-field sync differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// The fixture only means something where the reference declares both
	// delegated fields.
	var refFields map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "res.partner", "fields_get",
		[]interface{}{[]interface{}{"vat", "company_registry"}}, nil, &refFields); err != nil {
		t.Skipf("Odoo reference database %q has no res.partner model (%v)", refDB, err)
	}
	for _, field := range []string{"vat", "company_registry"} {
		if _, ok := refFields[field]; !ok {
			t.Skipf("Odoo reference database %q does not declare res.partner.%s; "+
				"this differential needs an Odoo 18 database", refDB, field)
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const prefix = "ZQ7ORM7C"
	companyAName := prefix + "-Company-A-" + suffix
	companyBName := prefix + "-Company-B-" + suffix
	childName := prefix + "-Contact-" + suffix
	vatA := "ZQ7VAT-A-" + suffix
	regA := "ZQ7REG-A-" + suffix
	vatA2 := "ZQ7VAT-A2-" + suffix
	vatB := "ZQ7VAT-B-" + suffix
	regB := "ZQ7REG-B-" + suffix
	regB2 := "ZQ7REG-B2-" + suffix

	var gA, gB, gChild, oA, oB, oChild int64
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the records. Contacts before their companies.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, model := range []string{"res.partner"} {
			for _, id := range []int64{gChild, gB, gA} {
				if id != 0 {
					h.godoDeleteModel(t, model, id)
				}
			}
			for _, id := range []int64{oChild, oB, oA} {
				if id != 0 {
					h.odooUnlinkModel(t, model, id)
				}
			}
		}
	})

	// 1. Create a company carrying both commercial fields, then a contact
	// parented to it. The contact must inherit both values on creation.
	gA = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": companyAName, "is_company": true, "vat": vatA, "company_registry": regA,
	})
	oA = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": companyAName, "is_company": true, "vat": vatA, "company_registry": regA,
	})
	gChild = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": childName, "parent_id": gA,
	})
	oChild = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": childName, "parent_id": oA,
	})

	assertCommercial := func(label string, gID, oID int64, wantVAT, wantReg string) {
		t.Helper()
		gRow := cfRead(t, h, "godo", "res.partner", gID, []string{"vat", "company_registry"})
		oRow := cfRead(t, h, "odoo", "res.partner", oID, []string{"vat", "company_registry"})
		gVAT, gReg := cfString(gRow["vat"]), cfString(gRow["company_registry"])
		oVAT, oReg := cfString(oRow["vat"]), cfString(oRow["company_registry"])
		if gVAT != wantVAT || gReg != wantReg {
			t.Errorf("%s: godo vat=%q company_registry=%q, want vat=%q company_registry=%q",
				label, gVAT, gReg, wantVAT, wantReg)
		}
		if oVAT != wantVAT || oReg != wantReg {
			t.Errorf("%s: reference vat=%q company_registry=%q, want vat=%q company_registry=%q",
				label, oVAT, oReg, wantVAT, wantReg)
		}
		if gVAT != oVAT || gReg != oReg {
			t.Errorf("%s: divergence: godo (vat=%q, company_registry=%q) != reference (vat=%q, company_registry=%q)",
				label, gVAT, gReg, oVAT, oReg)
		}
	}

	assertCommercial("created contact inherits the company commercial fields", gChild, oChild, vatA, regA)

	// 2. Writing a commercial field on the company propagates it downstream.
	cfWrite(t, h, "godo", "res.partner", gA, map[string]interface{}{"vat": vatA2})
	cfWrite(t, h, "odoo", "res.partner", oA, map[string]interface{}{"vat": vatA2})
	assertCommercial("writing vat on the company propagates to the contact", gChild, oChild, vatA2, regA)

	// 3. A second company, then re-parent the contact: both fields are copied
	// from the new commercial partner, replacing the old values.
	gB = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": companyBName, "is_company": true, "vat": vatB, "company_registry": regB,
	})
	oB = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": companyBName, "is_company": true, "vat": vatB, "company_registry": regB,
	})
	cfWrite(t, h, "godo", "res.partner", gChild, map[string]interface{}{"parent_id": gB})
	cfWrite(t, h, "odoo", "res.partner", oChild, map[string]interface{}{"parent_id": oB})
	assertCommercial("re-parenting copies both fields from the new company", gChild, oChild, vatB, regB)

	// 4. company_registry propagation on the new company.
	cfWrite(t, h, "godo", "res.partner", gB, map[string]interface{}{"company_registry": regB2})
	cfWrite(t, h, "odoo", "res.partner", oB, map[string]interface{}{"company_registry": regB2})
	assertCommercial("writing company_registry on the company propagates", gChild, oChild, vatB, regB2)

	// 5. A company with neither commercial field: its new contact must read the
	// fields back unset on both sides (the reference returns False), not as an
	// empty string. assertCommercial folds both into "", so compare raw values.
	var gC, gChildC, oC, oChildC int64
	t.Cleanup(func() {
		// Registered after the cleanup above, so it runs first, while the test
		// context is already canceled: use a fresh one here too.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, id := range []int64{gChildC, gC} {
			if id != 0 {
				h.godoDeleteModel(t, "res.partner", id)
			}
		}
		for _, id := range []int64{oChildC, oC} {
			if id != 0 {
				h.odooUnlinkModel(t, "res.partner", id)
			}
		}
	})
	companyCName := prefix + "-Company-C-" + suffix
	childCName := prefix + "-Contact-C-" + suffix
	gC = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": companyCName, "is_company": true})
	oC = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": companyCName, "is_company": true})
	gChildC = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{"name": childCName, "parent_id": gC})
	oChildC = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{"name": childCName, "parent_id": oC})
	gRow := cfRead(t, h, "godo", "res.partner", gChildC, []string{"vat", "company_registry"})
	oRow := cfRead(t, h, "odoo", "res.partner", oChildC, []string{"vat", "company_registry"})
	for _, field := range []string{"vat", "company_registry"} {
		if got, want := fmt.Sprintf("%v", gRow[field]), fmt.Sprintf("%v", oRow[field]); got != want {
			t.Errorf("contact of a company without %s: godo %s=%q, reference %s=%q", field, field, got, field, want)
		}
	}
}
