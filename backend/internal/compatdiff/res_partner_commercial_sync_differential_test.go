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
//  1. creating a contact with parent_id copies vat, company_registry and
//     industry_id from its company;
//  2. writing vat, company_registry or industry_id on the company propagates
//     the written value to its contact descendants;
//  3. re-parenting a contact copies all three fields from the new commercial
//     partner, overwriting whatever the contact held before.
//
// The reference's _commercial_fields() lists `industry_id` third, a many2one
// to res.partner.industry, which base ships with 21 seeded industries under
// base.res_partner_industry_<A..U>. godo now registers the model, the field and
// the seeds, so the fixture resolves one seed by xmlid on each side and uses
// that side's own id for the same industry.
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

	// The fixture only means something where the reference declares all three
	// delegated fields.
	var refFields map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "res.partner", "fields_get",
		[]interface{}{[]interface{}{"vat", "company_registry", "industry_id"}}, nil, &refFields); err != nil {
		t.Skipf("Odoo reference database %q has no res.partner model (%v)", refDB, err)
	}
	for _, field := range []string{"vat", "company_registry", "industry_id"} {
		if _, ok := refFields[field]; !ok {
			t.Skipf("Odoo reference database %q does not declare res.partner.%s; "+
				"this differential needs an Odoo 18 database", refDB, field)
		}
	}

	// industry_id is a many2one to the seeded res.partner.industry. Resolve two
	// seeds by xmlid on each side so each fixture uses its own system's id for
	// the same industry; godo seeds the reference's ids, so they must agree.
	industryA := cfResolveXMLID(t, h, "godo", "base", "res_partner_industry_A")
	refIndustryA := cfResolveXMLID(t, h, "odoo", "base", "res_partner_industry_A")
	industryC := cfResolveXMLID(t, h, "godo", "base", "res_partner_industry_C")
	refIndustryC := cfResolveXMLID(t, h, "odoo", "base", "res_partner_industry_C")
	if industryA != refIndustryA || industryC != refIndustryC {
		t.Errorf("seeded industry ids diverge: godo A=%d C=%d, reference A=%d C=%d",
			industryA, industryC, refIndustryA, refIndustryC)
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

	// 1. Create a company carrying the commercial fields, then a contact
	// parented to it. The contact must inherit them on creation.
	gA = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": companyAName, "is_company": true, "vat": vatA, "company_registry": regA, "industry_id": industryA,
	})
	oA = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": companyAName, "is_company": true, "vat": vatA, "company_registry": regA, "industry_id": refIndustryA,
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

	// assertIndustry compares the industry_id a row resolves to on both sides
	// against the expected per-side seed id, and against each other.
	assertIndustry := func(label string, gID, oID, wantG, wantO int64) {
		t.Helper()
		gRow := cfRead(t, h, "godo", "res.partner", gID, []string{"industry_id"})
		oRow := cfRead(t, h, "odoo", "res.partner", oID, []string{"industry_id"})
		gIndustry, oIndustry := contextRelationID(gRow["industry_id"]), contextRelationID(oRow["industry_id"])
		if gIndustry != wantG {
			t.Errorf("%s: godo industry_id=%d, want %d", label, gIndustry, wantG)
		}
		if oIndustry != wantO {
			t.Errorf("%s: reference industry_id=%d, want %d", label, oIndustry, wantO)
		}
		if gIndustry != oIndustry {
			t.Errorf("%s: divergence: godo industry_id=%d != reference industry_id=%d",
				label, gIndustry, oIndustry)
		}
	}

	assertCommercial("created contact inherits the company commercial fields", gChild, oChild, vatA, regA)
	assertIndustry("created contact inherits the company industry", gChild, oChild, industryA, refIndustryA)

	// 2. Writing a commercial field on the company propagates it downstream.
	cfWrite(t, h, "godo", "res.partner", gA, map[string]interface{}{"vat": vatA2})
	cfWrite(t, h, "odoo", "res.partner", oA, map[string]interface{}{"vat": vatA2})
	assertCommercial("writing vat on the company propagates to the contact", gChild, oChild, vatA2, regA)

	cfWrite(t, h, "godo", "res.partner", gA, map[string]interface{}{"industry_id": industryC})
	cfWrite(t, h, "odoo", "res.partner", oA, map[string]interface{}{"industry_id": refIndustryC})
	assertIndustry("writing industry_id on the company propagates to the contact", gChild, oChild, industryC, refIndustryC)

	// 3. A second company, then re-parent the contact: the commercial fields are
	// copied from the new commercial partner, replacing the old values.
	gB = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": companyBName, "is_company": true, "vat": vatB, "company_registry": regB, "industry_id": industryA,
	})
	oB = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": companyBName, "is_company": true, "vat": vatB, "company_registry": regB, "industry_id": refIndustryA,
	})
	cfWrite(t, h, "godo", "res.partner", gChild, map[string]interface{}{"parent_id": gB})
	cfWrite(t, h, "odoo", "res.partner", oChild, map[string]interface{}{"parent_id": oB})
	assertCommercial("re-parenting copies the new company commercial fields", gChild, oChild, vatB, regB)
	assertIndustry("re-parenting copies the new company industry", gChild, oChild, industryA, refIndustryA)

	// 4. company_registry propagation on the new company.
	cfWrite(t, h, "godo", "res.partner", gB, map[string]interface{}{"company_registry": regB2})
	cfWrite(t, h, "odoo", "res.partner", oB, map[string]interface{}{"company_registry": regB2})
	assertCommercial("writing company_registry on the company propagates", gChild, oChild, vatB, regB2)
	assertIndustry("company_registry propagation leaves industry_id alone", gChild, oChild, industryA, refIndustryA)

	// 5. A company with no commercial fields set: its new contact must read the
	// fields back unset on both sides (the reference returns False), not as an
	// empty string. assertCommercial folds the string fields into "", so compare
	// raw values; industry_id is compared as a numeric id.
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
	gRow := cfRead(t, h, "godo", "res.partner", gChildC, []string{"vat", "company_registry", "industry_id"})
	oRow := cfRead(t, h, "odoo", "res.partner", oChildC, []string{"vat", "company_registry", "industry_id"})
	for _, field := range []string{"vat", "company_registry"} {
		if got, want := fmt.Sprintf("%v", gRow[field]), fmt.Sprintf("%v", oRow[field]); got != want {
			t.Errorf("contact of a company without %s: godo %s=%q, reference %s=%q", field, field, got, field, want)
		}
	}
	gIndustryC, oIndustryC := contextRelationID(gRow["industry_id"]), contextRelationID(oRow["industry_id"])
	if gIndustryC != 0 || oIndustryC != 0 || gIndustryC != oIndustryC {
		t.Errorf("contact of a company without an industry: godo industry_id=%d, reference industry_id=%d, want both unset",
			gIndustryC, oIndustryC)
	}
}

// cfResolveXMLID resolves an ir.model.data xmlid on the given side to its
// record id via search_read. It fails the test when the xmlid is missing or
// ambiguous, so a fixture never silently runs against the wrong record.
func cfResolveXMLID(t *testing.T, h *diffHarness, side, module, name string) int64 {
	t.Helper()
	rows := cfSearchRead(t, h, side, "ir.model.data",
		[]interface{}{[]interface{}{"module", "=", module}, []interface{}{"name", "=", name}},
		[]string{"res_id"})
	if len(rows) != 1 {
		t.Fatalf("[%s] ir.model.data %s.%s returned %d rows, want exactly 1", side, module, name, len(rows))
	}
	return asInt64(rows[0]["res_id"])
}
