package compatdiff

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
	"time"
)

// Differential coverage for ORM-006 (computed/related fields). The ledger's
// open criterion names five legs; this test pins one concrete shared model for
// each against the pinned Odoo reference:
//
//  1. a stored compute recomputed by a dependency write and by an unlink:
//     sale.order amount_untaxed / amount_total after writing a line's
//     product_uom_qty and price_unit, and after unlinking a line;
//  2. a non-stored compute read and searched: res.partner display_name for a
//     company contact (parent_id set);
//  3. a search on a stored computed column: sale.order amount_total >= X;
//  4. a related field both systems expose read and searched: product.product
//     name (related to product_tmpl_id.name in the reference);
//  5. an inverse-writable computed field: none is exposed on the shared models
//     by either side's fields_get, so this leg is recorded as not comparable
//     rather than silently dropped.
//
// The reference database is the apps database (ODOO_REFERENCE_APPS_DB, default
// godo_ref_apps) because sale and product live there. Every record is named
// with the ZQ7 prefix and removed from both systems at the end, orders and
// children before their partners.
func TestComputedFieldsDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping computed-fields differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales and product modules installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order", "fields_get",
		[]interface{}{[]interface{}{"amount_total"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const prefix = "ZQ7ORM6"
	companyName := prefix + "-Company-" + suffix
	company2Name := prefix + "-Company2-" + suffix
	contactName := prefix + "-Contact-" + suffix
	productName := prefix + "-Product-" + suffix
	orderName := prefix + "-Order-" + suffix
	lineAName := prefix + "-LineA-" + suffix
	lineBName := prefix + "-LineB-" + suffix
	addrName := prefix + "-Addr-" + suffix
	personName := prefix + "-Person-" + suffix
	vatName := prefix + "-Vat-" + suffix
	emailFragment := "zq7email" + suffix
	refFragment := "ZQ7REF" + suffix
	vatFragment := "ZQ7VAT" + suffix
	registryFragment := "ZQ7REG" + suffix

	var gCompany, gContact, gProduct, gOrder, gLineA, gLineB int64
	var oCompany, oContact, oProduct, oOrder, oLineA, oLineB int64
	// res.partner display_name-search fixtures: a two-level chain (company >
	// address > person) and a standalone partner carrying the vat and
	// company_registry search columns.
	var gAddr, gPerson, gVat, gCompany2 int64
	var oAddr, oPerson, oVat, oCompany2 int64
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the records. Lines before their order,
		// products, then the child contact before its company: nothing is
		// removed while another record still points at it.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gLineA}, {"sale.order.line", gLineB},
			{"sale.order", gOrder}, {"product.product", gProduct},
			{"res.partner", gPerson}, {"res.partner", gAddr},
			{"res.partner", gVat}, {"res.partner", gContact}, {"res.partner", gCompany},
			{"res.partner", gCompany2},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", oLineA}, {"sale.order.line", oLineB},
			{"sale.order", oOrder}, {"product.product", oProduct},
			{"res.partner", oPerson}, {"res.partner", oAddr},
			{"res.partner", oVat}, {"res.partner", oContact}, {"res.partner", oCompany},
			{"res.partner", oCompany2},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	// Seed the same shape on both systems: a company with a child contact, a
	// product, an order and two lines (4 x 7 = 28 and 2 x 5 = 10).
	gCompany = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": companyName, "is_company": true})
	oCompany = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": companyName, "is_company": true})
	gContact = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": contactName, "parent_id": gCompany})
	oContact = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": contactName, "parent_id": oCompany})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName})
	// The reference product carries the default customer tax, which would make
	// amount_total diverge by the tax rate. godo has no account.tax model at
	// all (see computeOrderLineTax in modules/sales/logic.go), so there is
	// nothing to mirror on its side: its lines are tax-free by construction.
	// Clearing the reference product's taxes makes both fixtures tax-free and
	// lets this test compare the recompute of amount_total without conflating
	// it with the separately recorded absent-tax-model gap.
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{
		"name": productName, "taxes_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"name": orderName, "partner_id": gCompany})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"name": orderName, "partner_id": oCompany})

	lineValues := func(name string, qty, unit float64) map[string]interface{} {
		return map[string]interface{}{
			"name": name, "product_uom_qty": qty, "price_unit": unit,
		}
	}
	gLineA = h.godoCreateModel(t, "sale.order.line", mergeValues(lineValues(lineAName, 4, 7), map[string]interface{}{"order_id": gOrder, "product_id": gProduct}))
	oLineA = h.odooCreateModel(t, "sale.order.line", mergeValues(lineValues(lineAName, 4, 7), map[string]interface{}{"order_id": oOrder, "product_id": oProduct}))
	gLineB = h.godoCreateModel(t, "sale.order.line", mergeValues(lineValues(lineBName, 2, 5), map[string]interface{}{"order_id": gOrder, "product_id": gProduct}))
	oLineB = h.odooCreateModel(t, "sale.order.line", mergeValues(lineValues(lineBName, 2, 5), map[string]interface{}{"order_id": oOrder, "product_id": oProduct}))

	// Leg 1a: the stored compute sees both lines as created (28 + 10 = 38).
	gU, gT := cfOrderAmounts(t, h, "godo", gOrder)
	oU, oT := cfOrderAmounts(t, h, "odoo", oOrder)
	cfCheckAmounts(t, "amount after create (28 + 10)", gU, gT, 38)
	cfCheckAmounts(t, "reference amount after create (28 + 10)", oU, oT, 38)

	// Leg 1b: writing a line's product_uom_qty and price_unit recomputes the
	// parent's amount (10 x 3 + 10 = 40).
	cfWrite(t, h, "godo", "sale.order.line", gLineA, map[string]interface{}{"product_uom_qty": 10.0, "price_unit": 3.0})
	cfWrite(t, h, "odoo", "sale.order.line", oLineA, map[string]interface{}{"product_uom_qty": 10.0, "price_unit": 3.0})
	gU, gT = cfOrderAmounts(t, h, "godo", gOrder)
	oU, oT = cfOrderAmounts(t, h, "odoo", oOrder)
	cfCheckAmounts(t, "amount after dependency write (30 + 10)", gU, gT, 40)
	cfCheckAmounts(t, "reference amount after dependency write (30 + 10)", oU, oT, 40)

	// Leg 1c: unlinking the second line recomputes the parent again (30).
	cfExec(t, h, "godo", "sale.order.line", "unlink", []interface{}{[]interface{}{gLineB}}, nil)
	cfExec(t, h, "odoo", "sale.order.line", "unlink", []interface{}{[]interface{}{oLineB}}, nil)
	gLineB, oLineB = 0, 0
	gU, gT = cfOrderAmounts(t, h, "godo", gOrder)
	oU, oT = cfOrderAmounts(t, h, "odoo", oOrder)
	cfCheckAmounts(t, "amount after unlink (30)", gU, gT, 30)
	cfCheckAmounts(t, "reference amount after unlink (30)", oU, oT, 30)

	// Leg 3: a domain on the stored computed column. amount_total is 30 here,
	// so the >= 30 term keeps the order and the >= 1000 term excludes it. The
	// name term scopes the search to this fixture on the shared database.
	matchDomain := []interface{}{
		[]interface{}{"name", "=", orderName},
		[]interface{}{"amount_total", ">=", 30.0},
	}
	missDomain := []interface{}{
		[]interface{}{"name", "=", orderName},
		[]interface{}{"amount_total", ">=", 1000.0},
	}
	cfCheckCount(t, "stored compute search amount_total >= 30", cfSearchCount(t, h, "godo", "sale.order", matchDomain), cfSearchCount(t, h, "odoo", "sale.order", matchDomain), 1)
	cfCheckCount(t, "stored compute search amount_total >= 1000", cfSearchCount(t, h, "godo", "sale.order", missDomain), cfSearchCount(t, h, "odoo", "sale.order", missDomain), 0)

	// Leg 2: res.partner display_name is a non-stored compute. For a child
	// contact it is "Company, Contact" on both systems, and it must be
	// searchable even though it has no column.
	wantDisplay := companyName + ", " + contactName
	gDisplay := cfString(cfRead(t, h, "godo", "res.partner", gContact, []string{"display_name"})["display_name"])
	oDisplay := cfString(cfRead(t, h, "odoo", "res.partner", oContact, []string{"display_name"})["display_name"])
	if gDisplay != wantDisplay {
		t.Errorf("godo display_name = %q, want %q", gDisplay, wantDisplay)
	}
	if oDisplay != wantDisplay {
		t.Errorf("reference display_name = %q, want %q", oDisplay, wantDisplay)
	}
	cfCheckIDs(t, "display_name exact search",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "=", wantDisplay}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "=", wantDisplay}}, []string{"id"}),
		gContact, oContact)
	cfCheckIDs(t, "display_name ilike search",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", contactName}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", contactName}}, []string{"id"}),
		gContact, oContact)

	// The reference resolves a display_name search through _rec_names_search,
	// whose complete_name is the stored "Company, Contact" form, so the parent's
	// name matches the contact even though the contact's own name lacks it.
	// godo's declared mapping searches its stored complete_name, so the same set
	// comes back: the company by its own name and the child via its prefix.
	cfCheckIDSets(t, "display_name ilike parent name",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", companyName}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", companyName}}, []string{"id"}),
		[]int64{gCompany, gContact}, []int64{oCompany, oContact})

	// The stored complete_name is the column the reference searches. Read it
	// directly so a divergence in the stored value is reported, not only in a
	// search that happens to agree.
	gContactComplete := cfString(cfRead(t, h, "godo", "res.partner", gContact, []string{"complete_name"})["complete_name"])
	oContactComplete := cfString(cfRead(t, h, "odoo", "res.partner", oContact, []string{"complete_name"})["complete_name"])
	if gContactComplete != wantDisplay {
		t.Errorf("godo contact complete_name = %q, want %q", gContactComplete, wantDisplay)
	}
	if oContactComplete != wantDisplay {
		t.Errorf("reference contact complete_name = %q, want %q", oContactComplete, wantDisplay)
	}

	// Two-level chain: company > address > person. The reference prefixes the
	// person with its commercial company (the grandparent), not the direct
	// parent, and stores that in complete_name. The old SQL path matched only
	// parent_id.name, i.e. the address, so the person was missed.
	gAddr = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": addrName, "parent_id": gCompany})
	oAddr = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": addrName, "parent_id": oCompany})
	gPerson = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": personName, "parent_id": gAddr})
	oPerson = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": personName, "parent_id": oAddr})

	wantPerson := companyName + ", " + personName
	wantAddr := companyName + ", " + addrName
	if got := cfString(cfRead(t, h, "godo", "res.partner", gPerson, []string{"complete_name"})["complete_name"]); got != wantPerson {
		t.Errorf("godo two-level person complete_name = %q, want %q", got, wantPerson)
	}
	if got := cfString(cfRead(t, h, "odoo", "res.partner", oPerson, []string{"complete_name"})["complete_name"]); got != wantPerson {
		t.Errorf("reference two-level person complete_name = %q, want %q", got, wantPerson)
	}
	if got := cfString(cfRead(t, h, "godo", "res.partner", gAddr, []string{"display_name"})["display_name"]); got != wantAddr {
		t.Errorf("godo two-level address display_name = %q, want %q", got, wantAddr)
	}
	if got := cfString(cfRead(t, h, "odoo", "res.partner", oAddr, []string{"display_name"})["display_name"]); got != wantAddr {
		t.Errorf("reference two-level address display_name = %q, want %q", got, wantAddr)
	}
	cfCheckIDs(t, "display_name ilike two-level person name",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", personName}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", personName}}, []string{"id"}),
		gPerson, oPerson)
	// The company name now prefixes the company, its contact, the address and
	// the person, so all four match; the person must be found through its
	// grandparent's name, which parent_id.name alone would not return.
	cfCheckIDSets(t, "display_name ilike company of a two-level contact",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", companyName}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", companyName}}, []string{"id"}),
		[]int64{gCompany, gContact, gAddr, gPerson}, []int64{oCompany, oContact, oAddr, oPerson})

	// complete_name is stored and its compute depends on name and parent_id,
	// so the reference recomputes it on a name write and on a parent change.
	// godo must refresh the column, not keep the create-time string.
	renamedPerson := personName + "-Renamed"
	cfWrite(t, h, "godo", "res.partner", gPerson, map[string]interface{}{"name": renamedPerson})
	cfWrite(t, h, "odoo", "res.partner", oPerson, map[string]interface{}{"name": renamedPerson})
	wantRenamed := companyName + ", " + renamedPerson
	if got := cfString(cfRead(t, h, "godo", "res.partner", gPerson, []string{"complete_name"})["complete_name"]); got != wantRenamed {
		t.Errorf("godo complete_name after name write = %q, want %q", got, wantRenamed)
	}
	if got := cfString(cfRead(t, h, "odoo", "res.partner", oPerson, []string{"complete_name"})["complete_name"]); got != wantRenamed {
		t.Errorf("reference complete_name after name write = %q, want %q", got, wantRenamed)
	}

	// A parent change to a different commercial company must move the prefix
	// with it. godo's stored column and the reference's must both follow.
	gCompany2 = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": company2Name, "is_company": true})
	oCompany2 = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": company2Name, "is_company": true})
	cfWrite(t, h, "godo", "res.partner", gPerson, map[string]interface{}{"parent_id": gCompany2})
	cfWrite(t, h, "odoo", "res.partner", oPerson, map[string]interface{}{"parent_id": oCompany2})
	wantReparented := company2Name + ", " + renamedPerson
	if got := cfString(cfRead(t, h, "godo", "res.partner", gPerson, []string{"complete_name"})["complete_name"]); got != wantReparented {
		t.Errorf("godo complete_name after parent write = %q, want %q", got, wantReparented)
	}
	if got := cfString(cfRead(t, h, "odoo", "res.partner", oPerson, []string{"complete_name"})["complete_name"]); got != wantReparented {
		t.Errorf("reference complete_name after parent write = %q, want %q", got, wantReparented)
	}

	// The remaining _rec_names_search columns. An email and a ref fragment must
	// reach the contact; a vat and a company_registry fragment must reach a
	// standalone partner (set on a standalone partner so the reference's
	// commercial-field sync does not copy them onto children, which godo does
	// not model).
	cfWrite(t, h, "godo", "res.partner", gContact, map[string]interface{}{"email": emailFragment + "@example.com", "ref": refFragment})
	cfWrite(t, h, "odoo", "res.partner", oContact, map[string]interface{}{"email": emailFragment + "@example.com", "ref": refFragment})
	cfCheckIDs(t, "display_name ilike email fragment",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", emailFragment}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", emailFragment}}, []string{"id"}),
		gContact, oContact)
	cfCheckIDs(t, "display_name ilike ref fragment",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", refFragment}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", refFragment}}, []string{"id"}),
		gContact, oContact)

	gVat = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": vatName, "vat": vatFragment, "company_registry": registryFragment})
	oVat = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": vatName, "vat": vatFragment, "company_registry": registryFragment})
	cfCheckIDs(t, "display_name ilike vat fragment",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", vatFragment}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", vatFragment}}, []string{"id"}),
		gVat, oVat)
	cfCheckIDs(t, "display_name ilike company_registry fragment",
		cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", registryFragment}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"display_name", "ilike", registryFragment}}, []string{"id"}),
		gVat, oVat)

	// The operator matrix. The reference applies a display_name leaf to every
	// _rec_names_search column and combines the results: a disjunction for a
	// positive operator, a conjunction for a negated one, with each negated
	// column keeping its NULL branch (`col != v OR col IS NULL`). godo
	// translates the same leaves to SQL over its declared columns (or, for a
	// pattern this rewrite deliberately leaves alone, evaluates the computed
	// display_name), so every operator must return the same fixture set. The
	// shared database holds unrelated partners and a negated search would
	// return most of them, so each domain is scoped to the fixture ids.
	gScopeIDs := []interface{}{gCompany, gContact, gAddr, gPerson, gVat, gCompany2}
	oScopeIDs := []interface{}{oCompany, oContact, oAddr, oPerson, oVat, oCompany2}
	gWithoutContact := []int64{gCompany, gAddr, gPerson, gVat, gCompany2}
	oWithoutContact := []int64{oCompany, oAddr, oPerson, oVat, oCompany2}
	gCompanyContactAddr, oCompanyContactAddr := []int64{gCompany, gContact, gAddr}, []int64{oCompany, oContact, oAddr}
	gPersonVatCompany2, oPersonVatCompany2 := []int64{gPerson, gVat, gCompany2}, []int64{oPerson, oVat, oCompany2}
	gAll, oAll := []int64{gCompany, gContact, gAddr, gPerson, gVat, gCompany2}, []int64{oCompany, oContact, oAddr, oPerson, oVat, oCompany2}
	checkLeaf := func(scenario string, leaf []interface{}, gIDs, oIDs []int64) {
		t.Helper()
		cfCheckIDSets(t, scenario,
			cfSearchRead(t, h, "godo", "res.partner", []interface{}{[]interface{}{"id", "in", gScopeIDs}, leaf}, []string{"id"}),
			cfSearchRead(t, h, "odoo", "res.partner", []interface{}{[]interface{}{"id", "in", oScopeIDs}, leaf}, []string{"id"}),
			gIDs, oIDs)
	}
	for _, test := range []struct {
		name string
		leaf []interface{}
		gIDs []int64
		oIDs []int64
	}{
		{"display_name = full label", []interface{}{"display_name", "=", wantDisplay}, []int64{gContact}, []int64{oContact}},
		{"display_name != full label", []interface{}{"display_name", "!=", wantDisplay}, gWithoutContact, oWithoutContact},
		{"display_name in full label", []interface{}{"display_name", "in", []interface{}{wantDisplay}}, []int64{gContact}, []int64{oContact}},
		{"display_name not in full label", []interface{}{"display_name", "not in", []interface{}{wantDisplay}}, gWithoutContact, oWithoutContact},
		{"display_name like contact name", []interface{}{"display_name", "like", contactName}, []int64{gContact}, []int64{oContact}},
		{"display_name ilike contact name", []interface{}{"display_name", "ilike", contactName}, []int64{gContact}, []int64{oContact}},
		{"display_name not like contact name", []interface{}{"display_name", "not like", contactName}, gWithoutContact, oWithoutContact},
		{"display_name not ilike contact name", []interface{}{"display_name", "not ilike", contactName}, gWithoutContact, oWithoutContact},
		{"display_name =like company prefix", []interface{}{"display_name", "=like", companyName + "%"}, gCompanyContactAddr, oCompanyContactAddr},
		{"display_name =ilike company prefix", []interface{}{"display_name", "=ilike", strings.ToLower(companyName) + "%"}, gCompanyContactAddr, oCompanyContactAddr},
		{"display_name =like full contact label", []interface{}{"display_name", "=like", wantDisplay + "%"}, []int64{gContact}, []int64{oContact}},
		// The reference compares each _rec_names_search column, so a `not in`
		// on the short contact name keeps every row whose complete_name is the
		// longer "Company, Contact" label -- it is not the complement of an
		// `in` on the display_name (the contact itself is returned).
		{"display_name not in contact name", []interface{}{"display_name", "not in", []interface{}{contactName}}, gAll, oAll},
		{"display_name not like company prefix", []interface{}{"display_name", "not like", companyName + "%"}, gPersonVatCompany2, oPersonVatCompany2},
	} {
		checkLeaf(test.name, test.leaf, test.gIDs, test.oIDs)
	}

	// Leg 4: a related field both systems expose. fields_get is consulted first:
	// the reference declares product.product.name as related to
	// product_tmpl_id.name. godo carries the same values on the same field but
	// does not emit a `related` attribute in fields_get (recorded, not faked);
	// read and search must still agree.
	if got, want := cfRelatedAttribute(t, h, "odoo", "product.product", "name"), "product_tmpl_id.name"; got != want {
		t.Errorf("reference product.product.name related = %q, want %q", got, want)
	}
	if got := cfRelatedAttribute(t, h, "godo", "product.product", "name"); got != "" {
		t.Logf("godo now advertises product.product.name related=%q; update the ledger", got)
	} else {
		t.Logf("godo fields_get does not expose a related attribute for product.product.name (metadata-only gap)")
	}
	gProductRow := cfRead(t, h, "godo", "product.product", gProduct, []string{"name", "display_name"})
	oProductRow := cfRead(t, h, "odoo", "product.product", oProduct, []string{"name", "display_name"})
	if got := cfString(gProductRow["name"]); got != productName {
		t.Errorf("godo product name = %q, want %q", got, productName)
	}
	if got := cfString(oProductRow["name"]); got != productName {
		t.Errorf("reference product name = %q, want %q", got, productName)
	}
	if g, o := cfString(gProductRow["display_name"]), cfString(oProductRow["display_name"]); g != o {
		t.Errorf("product display_name diverges: godo %q != reference %q", g, o)
	}
	cfCheckIDs(t, "related field exact search",
		cfSearchRead(t, h, "godo", "product.product", []interface{}{[]interface{}{"name", "=", productName}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "product.product", []interface{}{[]interface{}{"name", "=", productName}}, []string{"id"}),
		gProduct, oProduct)
	cfCheckIDs(t, "related field ilike search",
		cfSearchRead(t, h, "godo", "product.product", []interface{}{[]interface{}{"name", "ilike", prefix + "-Product-"}}, []string{"id"}),
		cfSearchRead(t, h, "odoo", "product.product", []interface{}{[]interface{}{"name", "ilike", prefix + "-Product-"}}, []string{"id"}),
		gProduct, oProduct)

	// Leg 5: inverse-writable computed field. Neither side's fields_get exposes
	// an `inverse` attribute for the shared models this suite exercises, and
	// godo's registry has no inverse mechanism at all, so there is no shared
	// inverse field to compare. Recorded as not comparable.
	gInverse := cfInverseFields(t, h, "godo", "sale.order.line")
	oInverse := cfInverseFields(t, h, "odoo", "sale.order.line")
	t.Logf("ORM-006 inverse leg not comparable: fields_get inverse fields on sale.order.line: godo=%v reference=%v", gInverse, oInverse)
	if len(gInverse) != 0 {
		t.Errorf("godo unexpectedly reports inverse-writable fields %v; reconcile the ORM-006 inverse leg", gInverse)
	}
}

func mergeValues(base, extra map[string]interface{}) map[string]interface{} {
	merged := make(map[string]interface{}, len(base)+len(extra))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range extra {
		merged[key] = value
	}
	return merged
}

func cfOrderAmounts(t *testing.T, h *diffHarness, side string, orderID int64) (float64, float64) {
	t.Helper()
	row := cfRead(t, h, side, "sale.order", orderID, []string{"amount_untaxed", "amount_total"})
	return cfFloat(row["amount_untaxed"]), cfFloat(row["amount_total"])
}

func cfCheckAmounts(t *testing.T, scenario string, gotUntaxed, gotTotal, want float64) {
	t.Helper()
	if math.Abs(gotUntaxed-want) > 1e-6 || math.Abs(gotTotal-want) > 1e-6 {
		t.Errorf("%s: untaxed=%.2f total=%.2f, want both %.2f", scenario, gotUntaxed, gotTotal, want)
	}
}

func cfCheckCount(t *testing.T, scenario string, godoCount, odooCount, want float64) {
	t.Helper()
	if godoCount != want {
		t.Errorf("%s: godo search_count = %v, want %v", scenario, godoCount, want)
	}
	if odooCount != want {
		t.Errorf("%s: reference search_count = %v, want %v", scenario, odooCount, want)
	}
}

// cfCheckIDs asserts each side's search_read returned exactly the fixture row.
func cfCheckIDs(t *testing.T, scenario string, godoRows, odooRows []map[string]interface{}, godoID, odooID int64) {
	t.Helper()
	for _, check := range []struct {
		side string
		rows []map[string]interface{}
		id   int64
	}{{"godo", godoRows, godoID}, {"reference", odooRows, odooID}} {
		if len(check.rows) != 1 {
			t.Errorf("%s: %s returned %d rows, want 1", scenario, check.side, len(check.rows))
			continue
		}
		if got := asInt64(check.rows[0]["id"]); got != check.id {
			t.Errorf("%s: %s returned id %d, want %d", scenario, check.side, got, check.id)
		}
	}
}

// cfCheckIDSets asserts each side's search_read returned exactly the expected
// ids in any order. A display_name search that matches a stored complete_name
// can legitimately return more than one fixture row (the company and its
// contact), so the equality is over the whole set.
func cfCheckIDSets(t *testing.T, scenario string, godoRows, odooRows []map[string]interface{}, godoIDs, odooIDs []int64) {
	t.Helper()
	for _, check := range []struct {
		side string
		rows []map[string]interface{}
		ids  []int64
	}{{"godo", godoRows, godoIDs}, {"reference", odooRows, odooIDs}} {
		got := make([]int64, 0, len(check.rows))
		for _, row := range check.rows {
			got = append(got, asInt64(row["id"]))
		}
		want := append([]int64(nil), check.ids...)
		sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
		sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
		if len(got) != len(want) {
			t.Errorf("%s: %s returned ids %v, want %v", scenario, check.side, got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: %s returned ids %v, want %v", scenario, check.side, got, want)
				break
			}
		}
	}
}

// cfExec runs one execute_kw call and fails the test on a transport or RPC
// error, so each leg's assertion only has to reason about the result.
func cfExec(t *testing.T, h *diffHarness, side, model, method string, args []interface{}, kwargs map[string]interface{}) interface{} {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if side == "godo" {
		result, class, err = h.godoExecuteKW(t, model, method, args, kwargs)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, kwargs)
	}
	if err != nil {
		t.Fatalf("[%s] %s.%s transport error: %v", side, model, method, err)
	}
	if class != nil {
		t.Fatalf("[%s] %s.%s returned %s: %s", side, model, method, class.Name, class.Message)
	}
	return result
}

func cfWrite(t *testing.T, h *diffHarness, side, model string, id int64, values map[string]interface{}) {
	t.Helper()
	cfExec(t, h, side, model, "write", []interface{}{[]interface{}{id}, values}, nil)
}

func cfRead(t *testing.T, h *diffHarness, side, model string, id int64, fields []string) map[string]interface{} {
	t.Helper()
	result := cfExec(t, h, side, model, "read", []interface{}{[]interface{}{id}, fields}, nil)
	rows, ok := result.([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("[%s] %s read %d returned %#v, want exactly one row", side, model, id, result)
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("[%s] %s read %d returned a non-object row", side, model, id)
	}
	return row
}

func cfSearchRead(t *testing.T, h *diffHarness, side, model string, domain []interface{}, fields []string) []map[string]interface{} {
	t.Helper()
	result := cfExec(t, h, side, model, "search_read", []interface{}{domain}, map[string]interface{}{"fields": fields})
	rows, ok := result.([]interface{})
	if !ok {
		t.Fatalf("[%s] %s search_read returned %#v, want a list", side, model, result)
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		object, ok := row.(map[string]interface{})
		if !ok {
			t.Fatalf("[%s] %s search_read returned a non-object row", side, model)
		}
		out = append(out, object)
	}
	return out
}

func cfSearchCount(t *testing.T, h *diffHarness, side, model string, domain []interface{}) float64 {
	t.Helper()
	return cfFloat(cfExec(t, h, side, model, "search_count", []interface{}{domain}, nil))
}

// cfInverseFields asks fields_get for the `inverse` attribute and returns the
// sorted field names that carry a non-empty one.
func cfInverseFields(t *testing.T, h *diffHarness, side, model string) []string {
	t.Helper()
	result := cfExec(t, h, side, model, "fields_get", []interface{}{}, map[string]interface{}{
		"attributes": []string{"inverse"},
	})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("[%s] %s fields_get returned %#v, want an object", side, model, result)
	}
	var names []string
	for name, meta := range fields {
		attrs, ok := meta.(map[string]interface{})
		if !ok {
			continue
		}
		if inverse, present := attrs["inverse"]; present && inverse != nil && inverse != false && inverse != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// cfRelatedAttribute asks fields_get for the `related` attribute of a single
// field and returns it as a string ("" when absent or not a string).
func cfRelatedAttribute(t *testing.T, h *diffHarness, side, model, field string) string {
	t.Helper()
	result := cfExec(t, h, side, model, "fields_get", []interface{}{[]interface{}{field}}, map[string]interface{}{
		"attributes": []string{"related", "store", "compute"},
	})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("[%s] %s fields_get returned %#v, want an object", side, model, result)
	}
	attrs, ok := fields[field].(map[string]interface{})
	if !ok {
		return ""
	}
	if related, ok := attrs["related"].(string); ok {
		return related
	}
	return ""
}

func cfFloat(value interface{}) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case int64:
		return float64(typed)
	case int:
		return float64(typed)
	}
	return 0
}

func cfString(value interface{}) string {
	text, _ := value.(string)
	return text
}
