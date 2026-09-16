package compatdiff

import (
	"fmt"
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
