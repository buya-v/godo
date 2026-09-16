package compatdiff

import (
	"fmt"
	"sort"
	"testing"
	"time"
)

// TestDifferentialAccountMoveLineSubtotal pins TECH-004c against the pinned
// Odoo 18 reference (godo_ref_apps): the draft customer invoice's product-less
// lines carry the reference's discount / price_subtotal / price_total fields,
// and the move's amount_untaxed / amount_tax / amount_total agree on both
// sides.
//
// The reference's product-less lines have no tax by construction, so its
// line tax_ids are cleared explicitly like sale_invoice_differential_test.go
// clears its reference product's default taxes. godo has no account.tax model,
// so this compares tax-free lines only; the tax-bearing case is out of scope
// and recorded on the ledger.
//
// Both sides are read after the create and again after writing one line's
// discount to 50, so the recompute (price_subtotal 31.5 -> 15.75, move
// amount_total 43.4 -> 27.65) is part of the comparison rather than a
// create-only snapshot.
func TestDifferentialAccountMoveLineSubtotal(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	if !h.godoHasModel(t, "account.move") || !h.godoHasModel(t, "account.move.line") {
		t.Skip("godo does not expose account.move/account.move.line; skipping move line subtotal differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-Subtotal-Customer-%s", seedPrefix, suffix)
	invoiceDate := time.Now().Format("2006-01-02")

	var (
		gPartner, oPartner int64
		gMove, oMove       int64
		gSeededJournal     int64
		gSeededAccount     int64
	)

	// Best-effort removal of any ZQ7Subtotal leftovers from an interrupted run
	// before this one starts, so a stale partner cannot collide with the new
	// fixture. The live records created below are removed by the same helper.
	h.cleanupSubtotalFixture(t)

	t.Cleanup(func() {
		if gMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "godo", gMove)
		}
		if oMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "reference", oMove)
		}
		// The reference always has these; only godo's seeded ones are removed.
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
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
	// journal pointing at it, exactly as the sale-invoice differential does.
	// The reference's chart is fixed and never modified.
	account := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	journal := h.godoSaleJournalOrCreate(t, suffix, account, &gSeededJournal)
	oJournal, oAccount := h.odooSaleJournalAndIncomeAccount(t)

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customer})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customer})

	moveValues := func(side string, partner, journal, account int64) map[string]interface{} {
		line := func(name string, quantity, priceUnit, discount float64) map[string]interface{} {
			values := map[string]interface{}{
				"name":       name,
				"quantity":   quantity,
				"price_unit": priceUnit,
				"discount":   discount,
				"account_id": account,
			}
			// The reference defaults a line's taxes from its product; these
			// lines have no product, but the reference still declares the
			// field, so clear it to make the tax-free comparison explicit.
			if side == "reference" {
				values["tax_ids"] = []interface{}{[]interface{}{6, 0, []interface{}{}}}
			}
			return values
		}
		return map[string]interface{}{
			"name":         "/",
			"move_type":    "out_invoice",
			"partner_id":   partner,
			"journal_id":   journal,
			"invoice_date": invoiceDate,
			"date":         invoiceDate,
			"line_ids": []interface{}{
				[]interface{}{0, 0, line("ZQ7 line 1", 3, 10.5, 0)},
				[]interface{}{0, 0, line("ZQ7 line 2", 2, 7, 15)},
			},
		}
	}

	gMove = h.createModelRPC(t, "godo", "account.move", moveValues("godo", gPartner, journal, account))
	oMove = h.createModelRPC(t, "reference", "account.move", moveValues("reference", oPartner, oJournal, oAccount))

	// Create-time amounts: line 1 3 x 10.5 = 31.5, line 2 2 x 7 x 0.85 = 11.9,
	// so the invoice is 43.4 untaxed and 43.4 total.
	h.compareSubtotalMove(t, "after create", gMove, oMove, 43.4, 0, 43.4)

	// Writing the discount recomputes the line and the move on both sides.
	gFirstLine := h.subtotalProductLines(t, "godo", gMove)[0]
	oFirstLine := h.subtotalProductLines(t, "reference", oMove)[0]
	if got := subtotalFloat(gFirstLine["quantity"]); got != 3 {
		t.Fatalf("godo first product line quantity = %v, want 3", got)
	}
	if got := subtotalFloat(oFirstLine["quantity"]); got != 3 {
		t.Fatalf("reference first product line quantity = %v, want 3", got)
	}

	h.writeModelRPC(t, "godo", "account.move.line", asInt64(gFirstLine["id"]), map[string]interface{}{"discount": 50})
	h.writeModelRPC(t, "reference", "account.move.line", asInt64(oFirstLine["id"]), map[string]interface{}{"discount": 50})

	// 3 x 10.5 x 0.5 = 15.75; with the unchanged 11.9 line the invoice is
	// 27.65 untaxed and 27.65 total.
	h.compareSubtotalMove(t, "after discount write", gMove, oMove, 27.65, 0, 27.65)
}

// compareSubtotalMove asserts the two moves' header amounts equal the expected
// figures and equal each other, then compares their product lines field by
// field.
func (h *diffHarness) compareSubtotalMove(t *testing.T, stage string, gMove, oMove int64, wantUntaxed, wantTax, wantTotal float64) {
	t.Helper()

	headerFields := []interface{}{"amount_untaxed", "amount_tax", "amount_total"}
	gHeader := h.readModelRPC(t, "godo", "account.move", gMove, headerFields)
	oHeader := h.readModelRPC(t, "reference", "account.move", oMove, headerFields)

	for _, field := range []string{"amount_untaxed", "amount_tax", "amount_total"} {
		gValue := subtotalFloat(gHeader[field])
		oValue := subtotalFloat(oHeader[field])
		if gValue != oValue {
			t.Errorf("%s: move %s diverges: godo %v != reference %v", stage, field, gValue, oValue)
		}
	}
	if got := subtotalFloat(gHeader["amount_untaxed"]); got != wantUntaxed {
		t.Errorf("%s: godo amount_untaxed = %v, want %v", stage, got, wantUntaxed)
	}
	if got := subtotalFloat(gHeader["amount_tax"]); got != wantTax {
		t.Errorf("%s: godo amount_tax = %v, want %v", stage, got, wantTax)
	}
	if got := subtotalFloat(gHeader["amount_total"]); got != wantTotal {
		t.Errorf("%s: godo amount_total = %v, want %v", stage, got, wantTotal)
	}
	if got := subtotalFloat(oHeader["amount_untaxed"]); got != wantUntaxed {
		t.Errorf("%s: reference amount_untaxed = %v, want %v", stage, got, wantUntaxed)
	}
	if got := subtotalFloat(oHeader["amount_tax"]); got != wantTax {
		t.Errorf("%s: reference amount_tax = %v, want %v", stage, got, wantTax)
	}
	if got := subtotalFloat(oHeader["amount_total"]); got != wantTotal {
		t.Errorf("%s: reference amount_total = %v, want %v", stage, got, wantTotal)
	}

	gLines := h.subtotalProductLines(t, "godo", gMove)
	oLines := h.subtotalProductLines(t, "reference", oMove)
	if len(gLines) != 2 || len(oLines) != 2 {
		t.Fatalf("%s: product lines after read: godo %d, reference %d, want 2 on both", stage, len(gLines), len(oLines))
	}
	for i := range gLines {
		g, o := gLines[i], oLines[i]
		for _, field := range []string{"quantity", "price_unit", "discount", "price_subtotal", "price_total"} {
			if got, want := subtotalFloat(g[field]), subtotalFloat(o[field]); got != want {
				t.Errorf("%s: line %d %s diverges: godo %v != reference %v", stage, i, field, got, want)
			}
		}
	}
}

// subtotalProductLines reads the move's product lines (quantity > 0, which
// excludes the reference's payment-term line) in descending quantity order so
// the two sides line up regardless of their storage order.
func (h *diffHarness) subtotalProductLines(t *testing.T, side string, move int64) []map[string]interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", move}}
	fields := []interface{}{"id", "display_type", "quantity", "price_unit", "discount", "price_subtotal", "price_total"}
	records := asRecordList(t, side+" account.move.line search_read",
		h.callModelRPC(t, side, "account.move.line", "search_read", []interface{}{domain, fields}))

	lines := make([]map[string]interface{}, 0, len(records))
	for _, record := range records {
		if subtotalFloat(record["quantity"]) == 0 {
			continue
		}
		lines = append(lines, record)
	}
	sort.SliceStable(lines, func(i, j int) bool {
		return subtotalFloat(lines[i]["quantity"]) > subtotalFloat(lines[j]["quantity"])
	})
	return lines
}

// godoIncomeAccountOrCreate returns an income account id, creating a
// ZQ7-prefixed one (recorded for cleanup) when the database has none.
func (h *diffHarness) godoIncomeAccountOrCreate(t *testing.T, suffix string, seeded *int64) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"internal_type", "=", "income"}}
	records := h.godoSearchRecords(t, "account.account", domain, []interface{}{"id"}, 1, "id asc")
	if len(records) > 0 {
		return asInt64(records[0]["id"])
	}
	*seeded = h.createModelRPC(t, "godo", "account.account", map[string]interface{}{
		"code":          "ZQ7" + suffix[len(suffix)-6:],
		"name":          seedPrefix + " Product Sales " + suffix,
		"internal_type": "income",
	})
	return *seeded
}

// godoSaleJournalOrCreate returns a sale journal id, creating a ZQ7-prefixed
// one pointed at account (recorded for cleanup) when the database has none.
func (h *diffHarness) godoSaleJournalOrCreate(t *testing.T, suffix string, account int64, seeded *int64) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"type", "=", "sale"}}
	records := h.godoSearchRecords(t, "account.journal", domain, []interface{}{"id"}, 1, "id asc")
	if len(records) > 0 {
		return asInt64(records[0]["id"])
	}
	*seeded = h.createModelRPC(t, "godo", "account.journal", map[string]interface{}{
		"name":               seedPrefix + " Customer Invoices " + suffix,
		"code":               "Z" + suffix[len(suffix)-4:],
		"type":               "sale",
		"default_account_id": account,
	})
	return *seeded
}

// odooSaleJournalAndIncomeAccount resolves the reference's sale journal and
// the income account its product lines credit. It reads the pinned reference
// only and never changes it.
func (h *diffHarness) odooSaleJournalAndIncomeAccount(t *testing.T) (int64, int64) {
	t.Helper()
	var journals []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.journal", "search_read",
		[]interface{}{
			[]interface{}{[]interface{}{"type", "=", "sale"}},
			[]interface{}{"id", "default_account_id"},
		},
		map[string]interface{}{"limit": 1, "order": "id asc"}, &journals); err != nil {
		t.Fatalf("reference search_read account.journal: %v", err)
	}
	if len(journals) == 0 {
		t.Fatalf("reference has no sale journal")
	}
	journal := asInt64(journals[0]["id"])
	if account := m2oIDOrZero(journals[0]["default_account_id"]); account != 0 {
		return journal, account
	}

	var accounts []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.account", "search_read",
		[]interface{}{
			[]interface{}{[]interface{}{"account_type", "=", "income"}},
			[]interface{}{"id"},
		},
		map[string]interface{}{"limit": 1, "order": "id asc"}, &accounts); err != nil {
		t.Fatalf("reference search_read account.account: %v", err)
	}
	if len(accounts) == 0 {
		t.Fatalf("reference sale journal has no default account and no income account was found")
	}
	return journal, asInt64(accounts[0]["id"])
}

// resetAndDeleteSubtotalMove returns a move to draft (the reference refuses to
// unlink a posted move) and deletes it, ignoring errors so cleanup never masks
// the test result.
func (h *diffHarness) resetAndDeleteSubtotalMove(t *testing.T, side string, move int64) {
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

// cleanupSubtotalFixture removes ZQ7Subtotal partners and the moves that
// reference them on both sides, so an interrupted earlier run cannot collide
// with this fixture. It is best effort.
func (h *diffHarness) cleanupSubtotalFixture(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-Subtotal-"}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read",
				[]interface{}{domain, []interface{}{"id"}}))
		for _, partner := range partners {
			partnerID := asInt64(partner["id"])
			moves := asRecordList(t, side+" account.move search_read",
				h.callModelRPC(t, side, "account.move", "search_read",
					[]interface{}{
						[]interface{}{[]interface{}{"partner_id", "=", partnerID}},
						[]interface{}{"id"},
					}))
			for _, move := range moves {
				h.resetAndDeleteSubtotalMove(t, side, asInt64(move["id"]))
			}
			h.deleteModelRPC(t, side, "res.partner", partnerID)
		}
	}
}

// subtotalFloat reads a numeric field from a record, treating a non-numeric or
// missing value as zero so the comparisons read simply.
func subtotalFloat(value interface{}) float64 {
	number, _ := asFloat64(value)
	return number
}
