package compatdiff

import (
	"fmt"
	"math"
	"sort"
	"testing"
	"time"
)

// accountTaxPrefix names every record this differential creates on either
// side; all of them are removed by the cleanup helper.
const accountTaxPrefix = "ZQ7Tax"

// accountTaxStoredFields are the account.tax fields this slice models in
// backend/modules/accounting/models.go. Both sides' fields_get must declare
// them; the reference's wider field set (repartition lines, tax groups,
// country, ...) is logged as a divergence rather than asserted, because this
// slice implements only the stored fields godo can round-trip.
var accountTaxStoredFields = []string{
	"name", "amount", "amount_type", "type_tax_use", "price_include",
	"active", "company_id", "sequence",
}

// TestDifferentialAccountTax pins ACC-TAX-001 against the pinned Odoo 18
// reference (godo_ref_apps): a ZQ7 15% percent sale tax is created on both
// systems, attached to a draft customer invoice with one line (quantity 3,
// price unit 10.5), and the line's price_subtotal/price_total and the move's
// amount_untaxed/amount_tax/amount_total are compared after the create and
// again after writing discount 15 -- so the order of discount and tax is
// exercised, not just the create snapshot.
//
// The tax-free differential in account_move_line_subtotal_differential_test.go
// is deliberately left unchanged: it clears the reference's line taxes to keep
// its comparison comparable, and this file is the tax-bearing counterpart.
func TestDifferentialAccountTax(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	if !h.godoHasModel(t, "account.tax") {
		t.Skip("godo does not expose account.tax; skipping percent-tax differential")
	}
	if !h.godoHasModel(t, "account.move.line") {
		t.Skip("godo does not expose account.move.line; skipping percent-tax differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	taxName := fmt.Sprintf("%s Sale 15%% %s", accountTaxPrefix, suffix)
	customer := fmt.Sprintf("%s-Customer-%s", accountTaxPrefix, suffix)
	invoiceDate := time.Now().Format("2006-01-02")

	var (
		gPartner, oPartner int64
		gTax, oTax         int64
		gMove, oMove       int64
		gSeededJournal     int64
		gSeededAccount     int64
	)

	// Remove any leftovers from an interrupted earlier run before creating the
	// fixture; the records created below go through the same helper.
	h.cleanupAccountTaxFixture(t)

	t.Cleanup(func() {
		if gMove != 0 {
			h.taxResetAndDeleteMove(t, "godo", gMove)
		}
		if oMove != 0 {
			h.taxResetAndDeleteMove(t, "reference", oMove)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
		if gTax != 0 {
			h.deleteModelRPC(t, "godo", "account.tax", gTax)
		}
		if oTax != 0 {
			h.deleteModelRPC(t, "reference", "account.tax", oTax)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"account.journal", gSeededJournal},
			{"account.account", gSeededAccount},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
	})

	// The reference and godo must both advertise the stored tax fields.
	gFields := h.taxFieldSurface(t, "godo")
	oFields := h.taxFieldSurface(t, "reference")
	for _, name := range accountTaxStoredFields {
		if _, ok := gFields[name]; !ok {
			t.Errorf("godo account.tax fields_get is missing the modelled field %q", name)
		}
		if _, ok := oFields[name]; !ok {
			t.Errorf("reference account.tax fields_get is missing %q; the stored fields were mis-measured", name)
		}
	}
	h.logFieldDifference(t, "account.tax stored", gFields, oFields)

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal, exactly as the tax-free differential does. The reference's chart
	// is fixed and never modified.
	account := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	journal := h.godoSaleJournalOrCreate(t, suffix, account, &gSeededJournal)
	oJournal, oAccount := h.odooSaleJournalAndIncomeAccount(t)

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customer})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customer})

	taxValues := map[string]interface{}{
		"name":         taxName,
		"amount":       15.0,
		"amount_type":  "percent",
		"type_tax_use": "sale",
	}
	gTax = h.createModelRPC(t, "godo", "account.tax", taxValues)
	oTax = h.createModelRPC(t, "reference", "account.tax", taxValues)

	moveValues := func(partner, journal, account, tax int64) map[string]interface{} {
		values := map[string]interface{}{
			"name":       "ZQ7 tax line 1",
			"quantity":   3.0,
			"price_unit": 10.5,
			"discount":   0.0,
			"account_id": account,
			"tax_ids":    []interface{}{[]interface{}{6, 0, []interface{}{tax}}},
		}
		return map[string]interface{}{
			"name":         "/",
			"move_type":    "out_invoice",
			"partner_id":   partner,
			"journal_id":   journal,
			"invoice_date": invoiceDate,
			"date":         invoiceDate,
			"line_ids":     []interface{}{[]interface{}{0, 0, values}},
		}
	}

	gMove = h.createModelRPC(t, "godo", "account.move", moveValues(gPartner, journal, account, gTax))
	oMove = h.createModelRPC(t, "reference", "account.move", moveValues(oPartner, oJournal, oAccount, oTax))

	// 3 x 10.5 = 31.5 untaxed; 15% of that is 4.725, which rounds to 4.73, so
	// the invoice totals 36.23 on both sides.
	h.compareTaxMove(t, "after create (discount 0)", gMove, oMove)

	// Writing discount 15 recomputes the line and the move on both sides. The
	// discounted base is 26.775: the reference rounds the line subtotal to
	// 26.78, and the tax follows the discounted base rather than the
	// pre-discount one.
	gLine := h.taxLine(t, "godo", gMove)
	oLine := h.taxLine(t, "reference", oMove)
	h.writeModelRPC(t, "godo", "account.move.line", asInt64(gLine["id"]), map[string]interface{}{"discount": 15.0})
	h.writeModelRPC(t, "reference", "account.move.line", asInt64(oLine["id"]), map[string]interface{}{"discount": 15.0})

	h.compareTaxMove(t, "after discount write (discount 15)", gMove, oMove)
}

// TestDifferentialAccountTaxShapes pins ACC-TAX-002 against the pinned Odoo 18
// reference (godo_ref_apps): three invoice lines exercise the tax shapes the
// ACC-TAX-001 slice left out. A ZQ7 fixed tax (2.50 per unit) applies to a
// line of quantity 3, a line carries two percent taxes at once (15% and 5%),
// and a price-included 15% tax backs the tax out of the unit price. For each
// shape the line's price_subtotal/price_total and the move's
// amount_untaxed/amount_tax/amount_total are compared. The taxes are created on
// both sides from the same values; the reference derives price_include from
// price_include_override, so both keys are passed. This is the taxed
// counterpart of TestDifferentialAccountTax, which keeps its single percent
// scenario unchanged.
func TestDifferentialAccountTaxShapes(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	if !h.godoHasModel(t, "account.tax") {
		t.Skip("godo does not expose account.tax; skipping tax-shape differential")
	}
	if !h.godoHasModel(t, "account.move.line") {
		t.Skip("godo does not expose account.move.line; skipping tax-shape differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-ShapesCustomer-%s", accountTaxPrefix, suffix)
	invoiceDate := time.Now().Format("2006-01-02")

	var (
		gPartner, oPartner             int64
		gSeededJournal, gSeededAccount int64
		gMoves, oMoves                 []int64
		gTaxes, oTaxes                 []int64
	)

	// Remove any leftovers from an interrupted earlier run before creating the
	// fixture; the records created below go through the same helper.
	h.cleanupAccountTaxFixture(t)

	t.Cleanup(func() {
		for _, move := range gMoves {
			h.taxResetAndDeleteMove(t, "godo", move)
		}
		for _, move := range oMoves {
			h.taxResetAndDeleteMove(t, "reference", move)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
		for _, tax := range gTaxes {
			h.deleteModelRPC(t, "godo", "account.tax", tax)
		}
		for _, tax := range oTaxes {
			h.deleteModelRPC(t, "reference", "account.tax", tax)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"account.journal", gSeededJournal},
			{"account.account", gSeededAccount},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal, exactly as the other tax differentials do. The reference's chart
	// is fixed and never modified.
	account := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	journal := h.godoSaleJournalOrCreate(t, suffix, account, &gSeededJournal)
	oJournal, oAccount := h.odooSaleJournalAndIncomeAccount(t)

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customer})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customer})

	createTax := func(side string, values map[string]interface{}) int64 {
		id := h.createModelRPC(t, side, "account.tax", values)
		if side == "godo" {
			gTaxes = append(gTaxes, id)
		} else {
			oTaxes = append(oTaxes, id)
		}
		return id
	}
	fixedValues := map[string]interface{}{
		"name":   fmt.Sprintf("%s fixed 2.50 %s", accountTaxPrefix, suffix),
		"amount": 2.5, "amount_type": "fixed", "type_tax_use": "sale",
	}
	pct15Values := map[string]interface{}{
		"name":   fmt.Sprintf("%s 15%% %s", accountTaxPrefix, suffix),
		"amount": 15.0, "amount_type": "percent", "type_tax_use": "sale",
	}
	pct5Values := map[string]interface{}{
		"name":   fmt.Sprintf("%s 5%% %s", accountTaxPrefix, suffix),
		"amount": 5.0, "amount_type": "percent", "type_tax_use": "sale",
	}
	// The reference ignores a directly written price_include and derives it from
	// price_include_override; passing both keys sets the same state on each side.
	pct15IncludedValues := map[string]interface{}{
		"name":   fmt.Sprintf("%s 15%% included %s", accountTaxPrefix, suffix),
		"amount": 15.0, "amount_type": "percent", "type_tax_use": "sale",
		"price_include": true, "price_include_override": "tax_included",
	}

	gFixed, oFixed := createTax("godo", fixedValues), createTax("reference", fixedValues)
	gPct15, oPct15 := createTax("godo", pct15Values), createTax("reference", pct15Values)
	gPct5, oPct5 := createTax("godo", pct5Values), createTax("reference", pct5Values)
	gPct15Included, oPct15Included := createTax("godo", pct15IncludedValues), createTax("reference", pct15IncludedValues)

	moveValues := func(partner, journal, account int64, taxes ...int64) map[string]interface{} {
		taxRefs := make([]interface{}, 0, len(taxes))
		for _, tax := range taxes {
			taxRefs = append(taxRefs, tax)
		}
		line := map[string]interface{}{
			"name":       "ZQ7 tax shape line",
			"quantity":   3.0,
			"price_unit": 10.5,
			"discount":   0.0,
			"account_id": account,
			"tax_ids":    []interface{}{[]interface{}{6, 0, taxRefs}},
		}
		return map[string]interface{}{
			"name":         "/",
			"move_type":    "out_invoice",
			"partner_id":   partner,
			"journal_id":   journal,
			"invoice_date": invoiceDate,
			"date":         invoiceDate,
			"line_ids":     []interface{}{[]interface{}{0, 0, line}},
		}
	}

	// compareShape creates the same move on both sides, remembers them for
	// cleanup and compares the header amounts and the product line.
	compareShape := func(stage string, gTaxRefs, oTaxRefs []int64) {
		gMove := h.createModelRPC(t, "godo", "account.move", moveValues(gPartner, journal, account, gTaxRefs...))
		oMove := h.createModelRPC(t, "reference", "account.move", moveValues(oPartner, oJournal, oAccount, oTaxRefs...))
		gMoves = append(gMoves, gMove)
		oMoves = append(oMoves, oMove)
		h.compareTaxMove(t, stage, gMove, oMove)
	}

	// Fixed tax: 2.50 per unit on a quantity of 3 is 7.50 of tax, so the
	// untaxed base stays 31.50 and the total is 39.00.
	compareShape("fixed tax 2.50 x quantity 3", []int64{gFixed}, []int64{oFixed})

	// Two percent taxes on one line: 15% of 31.50 is 4.725 -> 4.73 and 5% is
	// 1.575 -> 1.58; summed per tax the line carries 6.31 of tax and totals
	// 37.81.
	compareShape("percent 15% + 5%", []int64{gPct15, gPct5}, []int64{oPct15, oPct5})

	// A price-included 15% tax backs the tax out of the 31.50 gross: the base
	// reads 27.39, the tax 4.11 and the total stays 31.50.
	compareShape("percent 15% price included", []int64{gPct15Included}, []int64{oPct15Included})
}

// taxFieldSurface runs fields_get on account.tax and returns the field-name
// set as a map for easy membership checks.
func (h *diffHarness) taxFieldSurface(t *testing.T, side string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, "account.tax", "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s account.tax fields_get returned %#v, want an object", side, result)
	}
	return fields
}

// logFieldDifference logs (without failing) the account.tax fields each side
// declares that the other does not, so the metadata gap stays visible in the
// ledger rather than being asserted away.
func (h *diffHarness) logFieldDifference(t *testing.T, label string, gFields, oFields map[string]interface{}) {
	t.Helper()
	var godoOnly, referenceOnly []string
	for name := range gFields {
		if _, ok := oFields[name]; !ok {
			godoOnly = append(godoOnly, name)
		}
	}
	for name := range oFields {
		if _, ok := gFields[name]; !ok {
			referenceOnly = append(referenceOnly, name)
		}
	}
	sort.Strings(godoOnly)
	sort.Strings(referenceOnly)
	t.Logf("%s fields_get: godo-only=%v reference-only=%v", label, godoOnly, referenceOnly)
}

// compareTaxMove reads both moves' header amounts and their taxed product
// line, logs every figure, and fails when any compared field diverges.
func (h *diffHarness) compareTaxMove(t *testing.T, stage string, gMove, oMove int64) {
	t.Helper()

	headerFields := []interface{}{"amount_untaxed", "amount_tax", "amount_total"}
	gHeader := h.readModelRPC(t, "godo", "account.move", gMove, headerFields)
	oHeader := h.readModelRPC(t, "reference", "account.move", oMove, headerFields)

	gLine := h.taxLine(t, "godo", gMove)
	oLine := h.taxLine(t, "reference", oMove)

	t.Logf("%s: godo untaxed=%v tax=%v total=%v subtotal=%v linetotal=%v",
		stage, gHeader["amount_untaxed"], gHeader["amount_tax"], gHeader["amount_total"],
		gLine["price_subtotal"], gLine["price_total"])
	t.Logf("%s: reference untaxed=%v tax=%v total=%v subtotal=%v linetotal=%v",
		stage, oHeader["amount_untaxed"], oHeader["amount_tax"], oHeader["amount_total"],
		oLine["price_subtotal"], oLine["price_total"])

	for _, field := range []string{"amount_untaxed", "amount_tax", "amount_total"} {
		gValue := taxFloat(gHeader[field])
		oValue := taxFloat(oHeader[field])
		if gValue != oValue {
			t.Errorf("%s: move %s diverges: godo %v != reference %v", stage, field, gValue, oValue)
		}
	}
	// The line subtotal is the figure this slice leaves untouched; the total is
	// where the percent tax has to line up with the reference.
	for _, field := range []string{"price_subtotal", "price_total"} {
		gValue := taxFloat(gLine[field])
		oValue := taxFloat(oLine[field])
		if gValue != oValue {
			t.Errorf("%s: line %s diverges: godo %v != reference %v", stage, field, gValue, oValue)
		}
	}
}

// taxLine reads the move's single taxed product line (quantity != 0, which
// excludes the reference's payment-term line).
func (h *diffHarness) taxLine(t *testing.T, side string, move int64) map[string]interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", move}}
	fields := []interface{}{"id", "quantity", "price_unit", "discount", "price_subtotal", "price_total"}
	records := asRecordList(t, side+" account.move.line search_read",
		h.callModelRPC(t, side, "account.move.line", "search_read", []interface{}{domain, fields}))
	lines := make([]map[string]interface{}, 0, len(records))
	for _, record := range records {
		if taxFloat(record["quantity"]) == 0 {
			continue
		}
		lines = append(lines, record)
	}
	if len(lines) != 1 {
		t.Fatalf("%s account.move.line search_read for move %d returned %d product lines, want 1", side, move, len(lines))
	}
	return lines[0]
}

// taxResetAndDeleteMove returns a move to draft (the reference refuses to
// unlink a posted move) and deletes it, ignoring errors so cleanup never masks
// the test result.
func (h *diffHarness) taxResetAndDeleteMove(t *testing.T, side string, move int64) {
	t.Helper()
	if side == "godo" {
		if _, _, err := h.godoExecuteKW(t, "account.move", "action_draft", []interface{}{[]interface{}{move}}, nil); err != nil {
			h.logf("godo action_draft account.move %d failed (continuing): %v", move, err)
		}
		h.deleteModelRPC(t, "godo", "account.move", move)
		return
	}
	if _, _, err := h.odooExecuteKW(t, "account.move", "button_draft", []interface{}{[]interface{}{move}}, nil); err != nil {
		h.logf("reference button_draft account.move %d failed (continuing): %v", move, err)
	}
	h.deleteModelRPC(t, "reference", "account.move", move)
}

// cleanupAccountTaxFixture removes this fixture's leftovers on both sides:
// moves before the partners they reference, then the ZQ7Tax taxes the moves
// carried.
func (h *diffHarness) cleanupAccountTaxFixture(t *testing.T) {
	t.Helper()
	partnerDomain := []interface{}{[]interface{}{"name", "ilike", accountTaxPrefix}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read", []interface{}{partnerDomain, []interface{}{"id"}}))
		for _, partner := range partners {
			partnerID := asInt64(partner["id"])
			moves := asRecordList(t, side+" account.move search_read",
				h.callModelRPC(t, side, "account.move", "search_read", []interface{}{
					[]interface{}{[]interface{}{"partner_id", "=", partnerID}},
					[]interface{}{"id"},
				}))
			for _, move := range moves {
				h.taxResetAndDeleteMove(t, side, asInt64(move["id"]))
			}
			h.deleteModelRPC(t, side, "res.partner", partnerID)
		}
		taxDomain := []interface{}{[]interface{}{"name", "ilike", accountTaxPrefix}}
		taxes := asRecordList(t, side+" account.tax search_read",
			h.callModelRPC(t, side, "account.tax", "search_read", []interface{}{taxDomain, []interface{}{"id"}}))
		for _, tax := range taxes {
			h.deleteModelRPC(t, side, "account.tax", asInt64(tax["id"]))
		}
	}
}

// taxFloat reads a numeric field, treating a non-numeric value as zero.
func taxFloat(value interface{}) float64 {
	number, _ := asFloat64(value)
	return number
}

// taxRound2 rounds a money value to the currency's two decimals. The reference
// returns unrounded float residues -- a 15% tax on 31.5 reads
// 4.729999999999997 -- so the differential compares rounded values rather than
// exact float equality.
func taxRound2(value float64) float64 {
	return math.Round(value*100) / 100
}

// TestDifferentialSaleOrderLineTax pins ACC-TAX-003 against the pinned Odoo 18
// reference: a ZQ7 15% percent sale tax is created on both systems and carried
// on a confirmed sale order's line (quantity 3, price unit 10.5). The order
// line's price_subtotal/price_tax/price_total and the order's
// amount_untaxed/amount_tax/amount_total are compared, then the draft invoice
// the order's wizard creates is compared on its product line's tax_ids and its
// amounts. It also pins the reference's split taxes field naming on both sides
// (APP-SALE-001e): sale.order.line serves tax_id and account.move.line serves
// tax_ids. The sale invoice lifecycle differential clears the reference line's
// taxes to keep its tax-free scenario comparable; this is its taxed
// counterpart, and it leaves that scenario untouched.
func TestDifferentialSaleOrderLineTax(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.tax") || !h.godoHasModel(t, "sale.order.line") ||
		!h.godoHasModel(t, "sale.advance.payment.inv") {
		t.Skip("godo does not expose account.tax, sale.order.line and sale.advance.payment.inv; skipping taxed sale order differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	taxName := fmt.Sprintf("%s Order 15%% %s", accountTaxPrefix, suffix)
	customer := fmt.Sprintf("%s-OrderCustomer-%s", accountTaxPrefix, suffix)
	productName := fmt.Sprintf("%s-OrderService-%s", accountTaxPrefix, suffix)

	var (
		gPartner, oPartner   int64
		gProduct, oProduct   int64
		gTax, oTax           int64
		gOrder, oOrder       int64
		gLine, oLine         int64
		gInvoices, oInvoices []int64
		gSeededAccount       int64
		gSeededJournal       int64
		gSeededReceivable    int64
	)

	h.cleanupAccountTaxFixture(t)

	t.Cleanup(func() {
		for _, id := range gInvoices {
			h.taxResetAndDeleteMove(t, "godo", id)
		}
		for _, id := range oInvoices {
			h.taxResetAndDeleteMove(t, "reference", id)
		}
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if gLine != 0 {
			h.deleteModelRPC(t, "godo", "sale.order.line", gLine)
		}
		if gOrder != 0 {
			h.deleteModelRPC(t, "godo", "sale.order", gOrder)
		}
		if oLine != 0 {
			h.deleteModelRPC(t, "reference", "sale.order.line", oLine)
		}
		if oOrder != 0 {
			h.deleteModelRPC(t, "reference", "sale.order", oOrder)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
		if gTax != 0 {
			h.deleteModelRPC(t, "godo", "account.tax", gTax)
		}
		if oTax != 0 {
			h.deleteModelRPC(t, "reference", "account.tax", oTax)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"account.journal", gSeededJournal},
			{"account.account", gSeededAccount},
			{"account.account", gSeededReceivable},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal, exactly as the tax-free differential does, plus a receivable
	// account the invoice's balancing payment_term line needs. The reference's
	// chart is fixed and never modified.
	account := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	h.godoSaleJournalOrCreate(t, suffix, account, &gSeededJournal)
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gSeededReceivable = h.createModelRPC(t, "godo", "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": accountTaxPrefix + " Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customer})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customer})
	gProduct = h.createModelRPC(t, "godo", "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.createModelRPC(t, "reference", "product.product", map[string]interface{}{"name": productName, "type": "service"})

	taxValues := map[string]interface{}{
		"name": taxName, "amount": 15.0, "amount_type": "percent", "type_tax_use": "sale",
	}
	gTax = h.createModelRPC(t, "godo", "account.tax", taxValues)
	oTax = h.createModelRPC(t, "reference", "account.tax", taxValues)

	gOrder = h.createModelRPC(t, "godo", "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.createModelRPC(t, "reference", "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.createModelRPC(t, "godo", "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 3.0, "price_unit": 10.5,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{gTax}}},
	})
	// Both sides name the order-line taxes tax_id; the invoice line's own link
	// is tax_ids on both sides (APP-SALE-001e).
	oLine = h.createModelRPC(t, "reference", "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 3.0, "price_unit": 10.5,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{oTax}}},
	})

	// APP-SALE-001e: the reference is deliberately inconsistent about the
	// taxes field name -- sale.order.line exposes tax_id while
	// account.move.line exposes tax_ids -- and godo must match that split
	// rather than unify the two. Both sides must serve exactly one of the
	// two names per model, as a many2many onto account.tax.
	for _, surface := range []struct {
		model  string
		want   string
		absent string
	}{
		{"sale.order.line", "tax_id", "tax_ids"},
		{"account.move.line", "tax_ids", "tax_id"},
	} {
		for _, side := range []string{"godo", "reference"} {
			result := h.callModelRPC(t, side, surface.model, "fields_get", []interface{}{
				[]interface{}{surface.want, surface.absent},
				[]interface{}{"type", "string", "relation", "store"},
			})
			defs, ok := result.(map[string]interface{})
			if !ok {
				t.Fatalf("%s %s.fields_get returned %T, want an object keyed by field name", side, surface.model, result)
			}
			def, ok := defs[surface.want].(map[string]interface{})
			if !ok {
				t.Errorf("%s %s does not serve %s: %v", side, surface.model, surface.want, defs)
				continue
			}
			if gotType, _ := def["type"].(string); gotType != "many2many" {
				t.Errorf("%s %s.%s type = %q, want many2many", side, surface.model, surface.want, gotType)
			}
			if gotRelation, _ := def["relation"].(string); gotRelation != "account.tax" {
				t.Errorf("%s %s.%s relation = %q, want account.tax", side, surface.model, surface.want, gotRelation)
			}
			if _, present := defs[surface.absent]; present {
				t.Errorf("%s %s serves %s as well as %s; the reference names only one", side, surface.model, surface.absent, surface.want)
			}
		}
	}

	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)

	// 3 x 10.5 = 31.5 untaxed; 15% of it is 4.725, which rounds to 4.73, so the
	// line and the order both read 31.5 / 4.73 / 36.23.
	wantLine := map[string]float64{"price_subtotal": 31.5, "price_tax": 4.73, "price_total": 36.23}
	wantHeader := map[string]float64{"amount_untaxed": 31.5, "amount_tax": 4.73, "amount_total": 36.23}

	orderLineFields := []interface{}{"price_subtotal", "price_tax", "price_total"}
	orderHeaderFields := []interface{}{"amount_untaxed", "amount_tax", "amount_total"}
	gLineRec := h.readModelRPC(t, "godo", "sale.order.line", gLine, orderLineFields)
	oLineRec := h.readModelRPC(t, "reference", "sale.order.line", oLine, orderLineFields)
	gOrderRec := h.readModelRPC(t, "godo", "sale.order", gOrder, orderHeaderFields)
	oOrderRec := h.readModelRPC(t, "reference", "sale.order", oOrder, orderHeaderFields)
	t.Logf("taxed order: godo line subtotal=%v tax=%v total=%v, order untaxed=%v tax=%v total=%v",
		gLineRec["price_subtotal"], gLineRec["price_tax"], gLineRec["price_total"],
		gOrderRec["amount_untaxed"], gOrderRec["amount_tax"], gOrderRec["amount_total"])
	t.Logf("taxed order: reference line subtotal=%v tax=%v total=%v, order untaxed=%v tax=%v total=%v",
		oLineRec["price_subtotal"], oLineRec["price_tax"], oLineRec["price_total"],
		oOrderRec["amount_untaxed"], oOrderRec["amount_tax"], oOrderRec["amount_total"])
	for _, field := range []string{"price_subtotal", "price_tax", "price_total"} {
		gValue, oValue := taxRound2(taxFloat(gLineRec[field])), taxRound2(taxFloat(oLineRec[field]))
		if gValue != wantLine[field] {
			t.Errorf("godo order line %s = %v, want %v", field, gValue, wantLine[field])
		}
		if oValue != wantLine[field] {
			t.Errorf("reference order line %s = %v, want %v", field, oValue, wantLine[field])
		}
	}
	for _, field := range []string{"amount_untaxed", "amount_tax", "amount_total"} {
		gValue, oValue := taxRound2(taxFloat(gOrderRec[field])), taxRound2(taxFloat(oOrderRec[field]))
		if gValue != wantHeader[field] {
			t.Errorf("godo order %s = %v, want %v", field, gValue, wantHeader[field])
		}
		if oValue != wantHeader[field] {
			t.Errorf("reference order %s = %v, want %v", field, oValue, wantHeader[field])
		}
	}

	// Invoice the taxed order. The product line inherits the order line's tax,
	// so the invoice recomputes 31.5 / 36.23 and the header reads
	// 31.5 / 4.73 / 36.23.
	oOrderName := h.odooOrderName(t, oOrder)
	gOrderName := h.godoOrderName(t, gOrder)

	gWizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizard}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices: %v %+v", err, class)
	}
	odooContext := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	var oWizard int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
	} else {
		oWizard = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizard}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices: %v %+v", err, class)
	}

	gMoves := h.godoSearchRecords(t, "account.move",
		[]interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move: %v", err)
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("invoices for the taxed order: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	gInvoice, oInvoice := asInt64(gMoves[0]["id"]), asInt64(oMoves[0]["id"])
	gInvoices = append(gInvoices, gInvoice)
	oInvoices = append(oInvoices, oInvoice)

	gInvRec := h.readModelRPC(t, "godo", "account.move", gInvoice, orderHeaderFields)
	oInvRec := h.readModelRPC(t, "reference", "account.move", oInvoice, orderHeaderFields)
	t.Logf("taxed invoice: godo untaxed=%v tax=%v total=%v, reference untaxed=%v tax=%v total=%v",
		gInvRec["amount_untaxed"], gInvRec["amount_tax"], gInvRec["amount_total"],
		oInvRec["amount_untaxed"], oInvRec["amount_tax"], oInvRec["amount_total"])
	for _, field := range []string{"amount_untaxed", "amount_tax", "amount_total"} {
		gValue, oValue := taxRound2(taxFloat(gInvRec[field])), taxRound2(taxFloat(oInvRec[field]))
		if gValue != wantHeader[field] {
			t.Errorf("godo invoice %s = %v, want %v", field, gValue, wantHeader[field])
		}
		if oValue != wantHeader[field] {
			t.Errorf("reference invoice %s = %v, want %v", field, oValue, wantHeader[field])
		}
	}

	// The product line carries the tax through to the invoice: the reference's
	// account.move.line.tax_ids and godo's account.move.line.tax_ids both hold
	// the one tax, and both recompute the same subtotal and total from it.
	gProdLine := h.saleInvoiceProductLine(t, "godo", gInvoice)
	oProdLine := h.saleInvoiceProductLine(t, "reference", oInvoice)
	t.Logf("taxed invoice line: godo subtotal=%v total=%v taxes=%d, reference subtotal=%v total=%v taxes=%d",
		gProdLine["price_subtotal"], gProdLine["price_total"], linkedCount(gProdLine["tax_ids"]),
		oProdLine["price_subtotal"], oProdLine["price_total"], linkedCount(oProdLine["tax_ids"]))
	if got, want := taxRound2(taxFloat(gProdLine["price_subtotal"])), wantLine["price_subtotal"]; got != want {
		t.Errorf("godo invoice line price_subtotal = %v, want %v", got, want)
	}
	if got, want := taxRound2(taxFloat(oProdLine["price_subtotal"])), wantLine["price_subtotal"]; got != want {
		t.Errorf("reference invoice line price_subtotal = %v, want %v", got, want)
	}
	if got, want := taxRound2(taxFloat(gProdLine["price_total"])), wantLine["price_total"]; got != want {
		t.Errorf("godo invoice line price_total = %v, want %v", got, want)
	}
	if got, want := taxRound2(taxFloat(oProdLine["price_total"])), wantLine["price_total"]; got != want {
		t.Errorf("reference invoice line price_total = %v, want %v", got, want)
	}
	if n := linkedCount(gProdLine["tax_ids"]); n != 1 {
		t.Errorf("godo invoice line tax_ids holds %d taxes, want the order line's one tax", n)
	}
	if n := linkedCount(oProdLine["tax_ids"]); n != 1 {
		t.Errorf("reference invoice line tax_ids holds %d taxes, want the order line's one tax", n)
	}
}

// saleInvoiceProductLine reads an invoice's single product line (quantity != 0,
// which excludes the reference's tax and payment-term lines) with its tax_ids
// and recomputed amounts.
func (h *diffHarness) saleInvoiceProductLine(t *testing.T, side string, move int64) map[string]interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", move}}
	fields := []interface{}{"id", "quantity", "price_unit", "price_subtotal", "price_total", "tax_ids"}
	records := asRecordList(t, side+" account.move.line search_read",
		h.callModelRPC(t, side, "account.move.line", "search_read", []interface{}{domain, fields}))
	var line map[string]interface{}
	for _, record := range records {
		if taxFloat(record["quantity"]) == 0 {
			continue
		}
		if line != nil {
			t.Fatalf("%s invoice %d has more than one product line", side, move)
		}
		line = record
	}
	if line == nil {
		t.Fatalf("%s invoice %d has no product line", side, move)
	}
	return line
}
