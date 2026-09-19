package compatdiff

import (
	"fmt"
	"regexp"
	"sort"
	"testing"
	"time"
)

// TestAccountLifecycleEndToEndDifferential runs APP-ACC-001o: ONE invoice is
// carried through every step -- create and balance, post, partial payment,
// remaining payment -- end to end on godo and on the pinned Odoo 18 reference,
// comparing at each step with each side's own ids.
//
// The three legs already pass in their own fixtures: the balanced post
// (TestAccountMoveBalanceError plus TestSaleInvoiceDifferential), the payment's
// balanced two-line entry (TestAccountPaymentDifferential), and the
// account.payment.register reconciliation (TestAccountPaymentRegisterDifferential).
// This test adds no model surface, no migration and no manifest bump; it only
// joins those legs into one continuous run where the same invoice that is
// posted is the one the payments reconcile.
//
// Deliberately out of scope, per the APP-ACC-001 criterion: bank-statement
// reconciliation, the in_payment state (the pinned community reference's
// account.move._get_invoice_in_payment_state() returns 'paid', so godo reaching
// paid directly is parity), currency and tax handling.
func TestAccountLifecycleEndToEndDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	for _, model := range []string{
		"account.payment.register", "account.partial.reconcile", "sale.advance.payment.inv", "account.move",
	} {
		if !h.godoHasModel(t, model) {
			t.Skipf("godo does not expose %s; skipping account lifecycle end-to-end differential", model)
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-Lifecycle-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-Lifecycle-Service-%s", seedPrefix, suffix)

	var (
		gPartner, oPartner                      int64
		gProduct, oProduct                      int64
		gOrder, oOrder                          int64
		gLine, oLine                            int64
		gInvoice, oInvoice                      int64
		gSeedAccount, gSeedJournal, gReceivable int64
		gWizards, oWizards                      []int64
		gPayments, oPayments                    []int64
	)

	t.Cleanup(func() {
		// The register wizard is transient on both systems; the reference only
		// allows unlink with the same active-records context, so it is best
		// effort and any leftover is reported by the caller's scan.
		for _, id := range gWizards {
			h.deleteModelRPC(t, "godo", "account.payment.register", id)
		}
		for _, id := range oWizards {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment.register", "unlink", id)
		}
		// Payments before the moves whose lines they reconciled, so removing
		// them drops the partial reconciles and frees the invoice.
		for _, id := range gPayments {
			h.accountPaymentCallBestEffort(t, "godo", "account.payment", "action_cancel", id)
			h.deleteModelRPC(t, "godo", "account.payment", id)
		}
		for _, id := range oPayments {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment", "action_cancel", id)
			h.deleteModelRPC(t, "reference", "account.payment", id)
		}
		if gInvoice != 0 {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, gInvoice, false)}, nil)
			h.deleteModelRPC(t, "godo", "account.move", gInvoice)
		}
		if oInvoice != 0 {
			// The reference only unlinks a draft entry, so reset first.
			h.accountPaymentCallBestEffort(t, "reference", "account.move", "button_draft", oInvoice)
			h.odooUnlinkModel(t, "account.move", oInvoice)
		}
		directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, directCancel)
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}}, directCancel)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "reference", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"account.journal", gSeedJournal}, {"account.account", gSeedAccount}, {"account.account", gReceivable}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		// A service product on an order whose lines and invoice are gone has
		// nothing pinning it, so it is deleted; only if a system refuses is it
		// archived, and the refusal is reported.
		if gProduct != 0 {
			h.deleteModelRPC(t, "godo", "product.product", gProduct)
			if h.godoRecordCount(t, "product.product", gProduct) > 0 {
				t.Errorf("godo ZQ7 service product %d could not be deleted; archiving", gProduct)
				h.godoArchiveModel(t, "product.product", gProduct)
			}
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
			if h.odooRecordCount(t, "product.product", oProduct) > 0 {
				t.Errorf("reference ZQ7 service product %d could not be deleted; archiving", oProduct)
				h.odooArchiveModel(t, "product.product", oProduct)
			}
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
			var remaining int64
			if err := h.odoo.ExecuteKW(h.ctx, "res.partner", "search_count",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", oPartner}}}, nil, &remaining); err == nil && remaining > 0 {
				t.Errorf("reference ZQ7 partner %d still present after the shared delete helper", oPartner)
				h.odooArchiveModel(t, "res.partner", oPartner)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal for the product lines and a receivable account for the invoice's
	// balancing payment_term line, exactly as TestAccountPaymentRegisterDifferential.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gSeedAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7P" + suffix[len(suffix)-6:], "name": seedPrefix + " Lifecycle Product Sales " + suffix,
			"account_type": "income",
		})
		gSeedJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Lifecycle Invoices " + suffix, "code": "ZL" + suffix[len(suffix)-5:],
			"type": "sale", "default_account_id": gSeedAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Lifecycle Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})

	// sumEntry totals a normalised entry's debits and credits.
	sumEntry := func(lines []accountPaymentLine) (float64, float64) {
		debit, credit := 0.0, 0.0
		for _, line := range lines {
			debit += line.debit
			credit += line.credit
		}
		return debit, credit
	}

	// moveLineRows reads a move's lines with the account m2o and display type
	// so a line's ROLE can be resolved through the shared identity helpers.
	// It is deliberately not accountPaymentLines: that normalises to account
	// CODES, which are not comparable here (godo's dev chart is not the
	// reference's, and Odoo 18 computes account.code from code_store).
	moveLineRows := func(side string, move int64) []map[string]interface{} {
		t.Helper()
		fields := []interface{}{"account_id", "display_type", "debit", "credit"}
		if side == "godo" {
			return h.godoSearchRecords(t, "account.move.line",
				[]interface{}{[]interface{}{"move_id", "=", move}}, fields, 10, "id asc")
		}
		var rows []map[string]interface{}
		if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
			[]interface{}{[]interface{}{[]interface{}{"move_id", "=", move}}},
			map[string]interface{}{"fields": fields}, &rows); err != nil {
			t.Fatalf("reference search_read account.move.line for move %d: %v", move, err)
		}
		return rows
	}

	// lineRole resolves one line row's account to that side's ROLE name through
	// the shared helpers. Accounting migration 000022 moved godo's stored
	// internal_type onto the reference's account_type vocabulary and
	// APP-ACC-001t renamed the field account_type, so godoAccountRole reads the
	// raw value with no normalisation and odooAccountRole reads the reference's
	// Odoo 18 account_type.
	lineRole := func(side string, row map[string]interface{}) string {
		t.Helper()
		if side == "godo" {
			return h.godoAccountRole(t, row["account_id"])
		}
		return h.odooAccountRole(t, row["account_id"])
	}

	// lineByDisplayType returns the single line row of the given display type.
	lineByDisplayType := func(side string, rows []map[string]interface{}, displayType string) map[string]interface{} {
		t.Helper()
		for _, row := range rows {
			if cfString(row["display_type"]) == displayType {
				return row
			}
		}
		t.Fatalf("%s move has no %s line among %d line(s)", side, displayType, len(rows))
		return nil
	}

	// paymentEntry returns a payment's two-line journal entry after asserting
	// it balances to wantAmount, the shape each leg already pins.
	paymentEntry := func(step, side string, payment int64, wantAmount float64) []accountPaymentLine {
		t.Helper()
		move := h.accountPaymentMoveID(t, side, payment)
		if move == 0 {
			t.Fatalf("%s %s payment %d has no journal entry", step, side, payment)
		}
		lines := h.accountPaymentLines(t, side, move)
		if len(lines) != 2 {
			t.Fatalf("%s %s payment %d move has %d lines, want 2", step, side, payment, len(lines))
		}
		debit, credit := sumEntry(lines)
		if debit != wantAmount || credit != wantAmount {
			t.Errorf("%s %s payment entry debit/credit = %v/%v, want %v on both", step, side, debit, credit, wantAmount)
		}
		return lines
	}

	// compareEntries compares two normalised entries line by line, keyed by
	// account code, the same fields TestAccountPaymentDifferential pins.
	compareEntries := func(step string, godoEntry, odooEntry []accountPaymentLine) {
		t.Helper()
		if len(godoEntry) != len(odooEntry) {
			t.Fatalf("%s entry line count: godo %d, reference %d", step, len(godoEntry), len(odooEntry))
		}
		sort.Slice(godoEntry, func(i, j int) bool { return godoEntry[i].accountCode < godoEntry[j].accountCode })
		sort.Slice(odooEntry, func(i, j int) bool { return odooEntry[i].accountCode < odooEntry[j].accountCode })
		for i := range godoEntry {
			g, o := godoEntry[i], odooEntry[i]
			if g.accountCode != o.accountCode {
				t.Errorf("%s line %d account code: godo %q != reference %q", step, i, g.accountCode, o.accountCode)
			}
			if g.debit != o.debit || g.credit != o.credit {
				t.Errorf("%s line %d debit/credit: godo %v/%v != reference %v/%v", step, i, g.debit, g.credit, o.debit, o.credit)
			}
			if g.partner != o.partner {
				t.Errorf("%s line %d partner: godo %q != reference %q", step, i, g.partner, o.partner)
			}
		}
	}

	// assertPartial reads the single partial reconcile matching the invoice's
	// lines and checks its amount and the two lines it joins.
	assertPartial := func(step, side string, invoice, payment int64, wantAmount float64) {
		t.Helper()
		lineIDs := invoiceLineIDList(t, h, side, invoice)
		rows := h.accountPaymentSearchRead(t, side, "account.partial.reconcile",
			[]interface{}{"|",
				[]interface{}{"debit_move_id", "in", lineIDs},
				[]interface{}{"credit_move_id", "in", lineIDs}},
			[]interface{}{"debit_move_id", "credit_move_id", "amount"})
		if len(rows) != 1 {
			t.Fatalf("%s %s: invoice %d has %d partial reconciles, want 1", step, side, invoice, len(rows))
		}
		row := rows[0]
		if got := cfNumeric(t, row["amount"]); got != wantAmount {
			t.Errorf("%s %s partial amount = %v, want %v", step, side, got, wantAmount)
		}
		debitLine := m2oIDOrZero(row["debit_move_id"])
		creditLine := m2oIDOrZero(row["credit_move_id"])
		if debitLine == 0 || creditLine == 0 {
			t.Fatalf("%s %s partial has no debit/credit line: %#v", step, side, row)
		}
		if move := h.moveOfLine(t, side, debitLine); move != invoice {
			t.Errorf("%s %s partial debit line %d belongs to move %d, want the invoice %d", step, side, debitLine, move, invoice)
		}
		paymentMove := h.accountPaymentMoveID(t, side, payment)
		if move := h.moveOfLine(t, side, creditLine); move != paymentMove {
			t.Errorf("%s %s partial credit line %d belongs to move %d, want the payment move %d", step, side, creditLine, move, paymentMove)
		}
	}

	// register opens the account.payment.register wizard the web client opens
	// and runs action_create_payments, returning the created payment id and
	// recording the wizard for cleanup.
	register := func(side string, invoice, journal int64, amount float64) (paymentID int64) {
		t.Helper()
		ctx := map[string]interface{}{
			"active_model": "account.move", "active_ids": []interface{}{invoice}, "active_id": invoice,
		}
		values := map[string]interface{}{
			"payment_date": "2026-09-14", "journal_id": journal, "amount": amount,
		}
		wizardID := firstID(h.callModelRPCContext(t, side, "account.payment.register", "create", []interface{}{values}, ctx))
		if side == "godo" {
			gWizards = append(gWizards, wizardID)
		} else {
			oWizards = append(oWizards, wizardID)
		}
		action := h.callModelRPCContext(t, side, "account.payment.register", "action_create_payments",
			[]interface{}{[]interface{}{wizardID}}, ctx)
		fields, ok := action.(map[string]interface{})
		if !ok {
			t.Fatalf("%s action_create_payments returned %#v, want an action object", side, action)
		}
		if got := cfString(fields["res_model"]); got != "account.payment" {
			t.Errorf("%s register action res_model = %q, want account.payment", side, got)
		}
		paymentID = asInt64(fields["res_id"])
		if paymentID == 0 {
			t.Fatalf("%s register action returned no res_id: %#v", side, fields)
		}
		return paymentID
	}

	// --- Step 1: one confirmed order for a ZQ7 service customer ------------
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderName, oOrderName := h.godoOrderName(t, gOrder), h.odooOrderName(t, oOrder)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	gOrderState := cfString(h.accountPaymentField(t, "godo", "sale.order", gOrder, "state"))
	oOrderState := cfString(h.accountPaymentField(t, "reference", "sale.order", oOrder, "state"))
	h.compareStringField(t, "confirmed order state", gOrderState, oOrderState)
	h.compareNumericField(t, "confirmed order amount_total",
		h.accountPaymentField(t, "godo", "sale.order", gOrder, "amount_total"),
		h.accountPaymentField(t, "reference", "sale.order", oOrder, "amount_total"))
	h.logf("equivalent: step 1 one ZQ7 service order confirmed (state %q, amount_total 100)", gOrderState)

	// --- Step 2: invoice it and assert the draft move balances -------------
	gWizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
		[]interface{}{[]interface{}{gWizard}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices: %v %+v", err, class)
	}
	odooContext := map[string]interface{}{"context": map[string]interface{}{
		"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext)
	if err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
	}
	oWizard := firstID(raw)
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
		[]interface{}{[]interface{}{oWizard}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices: %v %+v", err, class)
	}

	headerFields := []interface{}{"id", "move_type", "state", "partner_id", "amount_total"}
	gMoves := h.godoSearchRecords(t, "account.move",
		[]interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, headerFields, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": headerFields}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move: %v", err)
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("invoices for the order: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	gInvoice, oInvoice = asInt64(gMoves[0]["id"]), asInt64(oMoves[0]["id"])
	h.compareStringField(t, "draft invoice move_type", gMoves[0]["move_type"], oMoves[0]["move_type"])
	h.compareStringField(t, "draft invoice state", gMoves[0]["state"], oMoves[0]["state"])
	h.compareNumericField(t, "draft invoice amount_total", gMoves[0]["amount_total"], oMoves[0]["amount_total"])

	gDraftEntry := h.accountPaymentLines(t, "godo", gInvoice)
	oDraftEntry := h.accountPaymentLines(t, "reference", oInvoice)
	gDebit, gCredit := sumEntry(gDraftEntry)
	oDebit, oCredit := sumEntry(oDraftEntry)
	if gDebit != gCredit {
		t.Errorf("godo draft invoice does not balance: debit %v != credit %v", gDebit, gCredit)
	}
	if oDebit != oCredit {
		t.Errorf("reference draft invoice does not balance: debit %v != credit %v", oDebit, oCredit)
	}
	if gDebit != 100.0 || oDebit != 100.0 {
		t.Errorf("draft invoice total: godo debit %v, reference debit %v, want 100 each", gDebit, oDebit)
	}
	// The draft move's balance is the leg this step pins; account codes are not
	// compared because godo's dev chart seeds its own income account where the
	// reference has its chart (recorded in the evidence, not asserted away).
	if len(gDraftEntry) != 2 || len(oDraftEntry) != 2 {
		t.Fatalf("draft invoice lines: godo %d, reference %d, want 2 each", len(gDraftEntry), len(oDraftEntry))
	}
	gPairs := append([]accountPaymentLine(nil), gDraftEntry...)
	oPairs := append([]accountPaymentLine(nil), oDraftEntry...)
	sort.Slice(gPairs, func(i, j int) bool { return gPairs[i].debit < gPairs[j].debit })
	sort.Slice(oPairs, func(i, j int) bool { return oPairs[i].debit < oPairs[j].debit })
	for i := range gPairs {
		if gPairs[i].debit != oPairs[i].debit || gPairs[i].credit != oPairs[i].credit {
			t.Errorf("draft invoice line %d debit/credit: godo %v/%v != reference %v/%v",
				i, gPairs[i].debit, gPairs[i].credit, oPairs[i].debit, oPairs[i].credit)
		}
	}
	// Line IDENTITY: the product line credits the income account and the
	// payment-term line debits the receivable account, on BOTH sides -- the
	// assertion TestSaleInvoiceDifferential already makes
	// (sale_invoice_differential_test.go:255-264) and the coverage this
	// end-to-end run was missing. Only the ROLE is compared: godo's dev chart
	// is not the reference's and Odoo 18 computes account.code from
	// code_store, so codes are meaningless here.
	gDraftRows, oDraftRows := moveLineRows("godo", gInvoice), moveLineRows("reference", oInvoice)
	if len(gDraftRows) != 2 || len(oDraftRows) != 2 {
		t.Fatalf("draft invoice line rows: godo %d, reference %d, want 2 each", len(gDraftRows), len(oDraftRows))
	}
	gProductRow := lineByDisplayType("godo", gDraftRows, "product")
	gTermRow := lineByDisplayType("godo", gDraftRows, "payment_term")
	oProductRow := lineByDisplayType("reference", oDraftRows, "product")
	oTermRow := lineByDisplayType("reference", oDraftRows, "payment_term")
	for _, check := range []struct {
		label, got, want string
	}{
		{"godo product line account role", lineRole("godo", gProductRow), "income"},
		{"reference product line account role", lineRole("reference", oProductRow), "income"},
		{"godo payment-term line account role", lineRole("godo", gTermRow), "asset_receivable"},
		{"reference payment-term line account role", lineRole("reference", oTermRow), "asset_receivable"},
	} {
		if check.got != check.want {
			t.Errorf("%s = %q, want %q", check.label, check.got, check.want)
		}
	}
	h.logf("equivalent: step 2 draft invoice account roles -> product line 'income' and payment-term line 'asset_receivable' on both")
	h.logf("equivalent: step 2 create_invoices -> one draft out_invoice, balanced on both (godo debit %v = credit %v, reference debit %v = credit %v)",
		gDebit, gCredit, oDebit, oCredit)

	// --- Step 3: post the invoice and compare state and name form ----------
	h.godoExecuteKWRequired(t, "account.move", "action_post", gInvoice)
	h.odooExecuteKWRequired(t, "account.move", "action_post", oInvoice)
	gPosted := h.godoMoveFields(t, gInvoice, []string{"state", "name"})
	oPosted := h.odooMoveFields(t, oInvoice, []string{"state", "name"})
	h.compareStringField(t, "posted invoice state", gPosted["state"], oPosted["state"])
	sequenceName := regexp.MustCompile(`^[A-Z0-9]+/\d{4}/\d{5}$`)
	gName, _ := gPosted["name"].(string)
	oName, _ := oPosted["name"].(string)
	if !sequenceName.MatchString(gName) {
		t.Errorf("godo posted invoice name %q, want the journal-sequence form <code>/<year>/<5 digits>", gName)
	}
	if !sequenceName.MatchString(oName) {
		t.Errorf("reference posted invoice name %q, want the journal-sequence form <code>/<year>/<5 digits>", oName)
	}
	h.logf("equivalent: step 3 action_post -> state %q and journal-sequence name (godo %q, reference %q)",
		gPosted["state"], gName, oName)

	gStateBefore := cfString(h.accountPaymentField(t, "godo", "account.move", gInvoice, "payment_state"))
	oStateBefore := cfString(h.accountPaymentField(t, "reference", "account.move", oInvoice, "payment_state"))
	if gStateBefore != oStateBefore {
		t.Errorf("invoice payment_state before any payment: godo %q != reference %q", gStateBefore, oStateBefore)
	}
	if gStateBefore != "not_paid" {
		t.Errorf("invoice payment_state before any payment = %q, want not_paid", gStateBefore)
	}
	h.logf("equivalent: invoice payment_state before any payment -> %q on both", gStateBefore)

	// --- Step 4: register a PARTIAL payment of 40 --------------------------
	gJournal := h.accountPaymentJournalID(t, "godo", "BNK1")
	oJournal := h.accountPaymentJournalID(t, "reference", "BNK1")

	gPaymentA := register("godo", gInvoice, gJournal, 40.0)
	oPaymentA := register("reference", oInvoice, oJournal, 40.0)
	gPayments, oPayments = append(gPayments, gPaymentA), append(oPayments, oPaymentA)

	compareEntries("partial payment", paymentEntry("partial payment", "godo", gPaymentA, 40.0),
		paymentEntry("partial payment", "reference", oPaymentA, 40.0))
	assertPartial("partial payment", "godo", gInvoice, gPaymentA, 40.0)
	assertPartial("partial payment", "reference", oInvoice, oPaymentA, 40.0)

	// Line IDENTITY on the payment's two-line entry: for an inbound customer
	// payment the liquidity side debits the outstanding-receipts account and
	// the counterpart credits the receivable account. Compare the ROLES, not
	// the codes: accounting migration 000022 moved godo's stored internal_type
	// onto the reference's own account_type vocabulary and APP-ACC-001t renamed
	// the field, so both sides must now agree on the outstanding-receipts role
	// too.
	paymentEntryRoles := func(side string, payment int64) (liquidity, receivable string) {
		t.Helper()
		rows := moveLineRows(side, h.accountPaymentMoveID(t, side, payment))
		if len(rows) != 2 {
			t.Fatalf("%s payment %d move line rows = %d, want 2", side, payment, len(rows))
		}
		for _, row := range rows {
			debit, ok := numericFrom(row["debit"])
			if !ok {
				t.Fatalf("%s payment %d line debit not numeric: %#v", side, payment, row)
			}
			if debit > 0 {
				liquidity = lineRole(side, row)
			} else {
				receivable = lineRole(side, row)
			}
		}
		return liquidity, receivable
	}
	gLiqRole, gRecvRole := paymentEntryRoles("godo", gPaymentA)
	oLiqRole, oRecvRole := paymentEntryRoles("reference", oPaymentA)
	if gRecvRole != oRecvRole {
		t.Errorf("partial payment receivable line role: godo %q != reference %q", gRecvRole, oRecvRole)
	}
	if gRecvRole != "asset_receivable" {
		t.Errorf("godo partial payment receivable line role = %q, want asset_receivable", gRecvRole)
	}
	if gLiqRole != oLiqRole {
		t.Errorf("partial payment outstanding-receipts line role: godo %q != reference %q", gLiqRole, oLiqRole)
	}
	if gLiqRole != "asset_current" {
		t.Errorf("partial payment outstanding-receipts line role = %q, want asset_current", gLiqRole)
	}
	h.logf("equivalent: step 4 payment entry account roles -> outstanding-receipts line %q and receivable line %q on both", gLiqRole, gRecvRole)

	gResidual := cfNumeric(t, h.accountPaymentField(t, "godo", "account.move", gInvoice, "amount_residual"))
	oResidual := cfNumeric(t, h.accountPaymentField(t, "reference", "account.move", oInvoice, "amount_residual"))
	if gResidual != 60.0 || oResidual != 60.0 {
		t.Errorf("invoice amount_residual after the partial payment: godo %v, reference %v, want 60 each", gResidual, oResidual)
	}
	gState := cfString(h.accountPaymentField(t, "godo", "account.move", gInvoice, "payment_state"))
	oState := cfString(h.accountPaymentField(t, "reference", "account.move", oInvoice, "payment_state"))
	if gState != oState {
		t.Errorf("invoice payment_state after the partial payment: godo %q != reference %q", gState, oState)
	}
	h.logf("equivalent: step 4 partial payment 40 -> two-line entry, one partial reconcile, invoice amount_residual %v and payment_state %q on both",
		gResidual, gState)

	// --- Step 5: register the remaining 60 and reach paid ------------------
	gPaymentB := register("godo", gInvoice, gJournal, 60.0)
	oPaymentB := register("reference", oInvoice, oJournal, 60.0)
	gPayments, oPayments = append(gPayments, gPaymentB), append(oPayments, oPaymentB)

	compareEntries("remaining payment", paymentEntry("remaining payment", "godo", gPaymentB, 60.0),
		paymentEntry("remaining payment", "reference", oPaymentB, 60.0))

	gFinalResidual := cfNumeric(t, h.accountPaymentField(t, "godo", "account.move", gInvoice, "amount_residual"))
	oFinalResidual := cfNumeric(t, h.accountPaymentField(t, "reference", "account.move", oInvoice, "amount_residual"))
	if gFinalResidual != 0.0 || oFinalResidual != 0.0 {
		t.Errorf("invoice amount_residual after the remaining payment: godo %v, reference %v, want 0 each",
			gFinalResidual, oFinalResidual)
	}
	gFinalState := cfString(h.accountPaymentField(t, "godo", "account.move", gInvoice, "payment_state"))
	oFinalState := cfString(h.accountPaymentField(t, "reference", "account.move", oInvoice, "payment_state"))
	if gFinalState != oFinalState {
		t.Errorf("invoice payment_state after the remaining payment: godo %q != reference %q", gFinalState, oFinalState)
	}
	if gFinalState != "paid" {
		t.Errorf("godo invoice payment_state after the remaining payment = %q, want paid", gFinalState)
	}
	h.logf("equivalent: step 5 remaining payment 60 -> invoice amount_residual %v and payment_state %q on both",
		gFinalResidual, gFinalState)

	h.logf("equivalent: one invoice carried through create, post, partial payment and full payment end to end on both systems")
}
