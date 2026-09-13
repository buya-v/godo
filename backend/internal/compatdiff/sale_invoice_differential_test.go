package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestSaleInvoiceDifferential covers the invoice step of APP-SALE-001's
// quotation to order to delivery/invoice scenario. In the pinned reference the
// sale.advance.payment.inv wizard's create_invoices turns a confirmed order into
// one draft customer invoice (move_type out_invoice) whose origin is the order
// name, with one product line per order line, and records the invoiced
// quantity on the order line. A second call finds nothing left to invoice and
// raises UserError instead of invoicing again.
//
// Every invoice line is compared, including the reference's balancing
// payment_term line: it lands on the receivable account and debits the invoice
// total, while the product line credits the income account with its subtotal,
// so the move's debits equal its credits.
//
// Services keep the scenario free of stock moves, and the reference line's
// default tax is cleared as TestSaleLifecycleDifferential does, because godo
// has no account.tax. godo's wizard takes its order in sale_order_id where the
// reference reads the call context's active_ids (recorded divergence).
func TestSaleInvoiceDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.advance.payment.inv") || !h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose sale.advance.payment.inv and account.move; skipping sale invoice differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-SaleInvoice-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-SaleInvoice-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, gOrder, gLine, gAccount, gJournal, gReceivable int64
		oPartner, oProduct, oOrder, oLine                                  int64
		gInvoices, oInvoices                                               []int64
	)
	t.Cleanup(func() {
		for _, id := range gInvoices {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, id, false)}, nil)
			h.godoDeleteModel(t, "account.move", id)
		}
		for _, id := range oInvoices {
			h.odooUnlinkModel(t, "account.move", id)
		}
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, nil)
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}, {"account.journal", gJournal}, {"account.account", gAccount}, {"account.account", gReceivable}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.godoDeleteModel(t, "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.odooUnlinkModel(t, "res.partner", oPartner)
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it for the product lines, and a receivable account
	// for the invoice's balancing payment_term line.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7" + suffix[len(suffix)-6:], "name": seedPrefix + " Product Sales " + suffix,
			"internal_type": "income",
		})
		gJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Customer Invoices " + suffix, "code": "Z" + suffix[len(suffix)-4:],
			"type": "sale", "default_account_id": gAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"internal_type", "in", []interface{}{"receivable", "asset_receivable"}}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Account Receivable " + suffix,
			"internal_type": "receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0, "tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderName, oOrderName := h.godoOrderName(t, gOrder), h.odooOrderName(t, oOrder)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	h.compareInvoiceLineState(t, "confirmed order", gLine, oLine, 0, "to invoice")

	// Step 1: the regular invoice. Each side drives its own wizard shape.
	gWizard := h.godoCreateModel(t, "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_id": gOrder, "advance_payment_method": "delivered",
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

	headerFields := []interface{}{"id", "move_type", "state", "partner_id", "invoice_origin", "amount_untaxed", "amount_total"}
	gMoves := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, headerFields, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": headerFields}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move: %v", err)
	}
	for _, m := range gMoves {
		gInvoices = append(gInvoices, asInt64(m["id"]))
	}
	for _, m := range oMoves {
		oInvoices = append(oInvoices, asInt64(m["id"]))
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("invoices for the order: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	g, o := gMoves[0], oMoves[0]
	for _, field := range []string{"move_type", "state"} {
		if g[field] != o[field] {
			t.Errorf("invoice %s diverges: godo %v, reference %v", field, g[field], o[field])
		}
	}
	if o["move_type"] != "out_invoice" || o["state"] != "draft" {
		t.Errorf("reference invoice is %v/%v, want out_invoice/draft", o["move_type"], o["state"])
	}
	if m2oIDOrZero(g["partner_id"]) != gPartner || m2oIDOrZero(o["partner_id"]) != oPartner {
		t.Errorf("invoice partner: godo %v (want %d), reference %v (want %d)", g["partner_id"], gPartner, o["partner_id"], oPartner)
	}
	for _, field := range []string{"amount_untaxed", "amount_total"} {
		gv, _ := numericFrom(g[field])
		ov, _ := numericFrom(o[field])
		if gv != 20 || ov != 20 {
			t.Errorf("invoice %s: godo %v, reference %v, want 20 on both", field, g[field], o[field])
		}
	}

	// Step 2: every invoice line, including the reference's balancing
	// payment_term line on the receivable account. The product line carries
	// the order line's product, quantity and unit price and credits the income
	// account with its subtotal; the payment_term line carries no product and
	// debits the receivable account with the invoice total, so the move's
	// debits equal its credits.
	lineFields := []interface{}{"display_type", "account_id", "debit", "credit", "balance", "product_id", "quantity", "price_unit"}
	gLines := h.godoSearchRecords(t, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", gInvoices[0]}},
		lineFields, 10, "id asc")
	var oLines []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"move_id", "=", oInvoices[0]}}},
		map[string]interface{}{"fields": lineFields}, &oLines); err != nil {
		t.Fatalf("reference search_read account.move.line: %v", err)
	}
	wantTypes := []string{"product", "payment_term"}
	if len(gLines) != len(wantTypes) || len(oLines) != len(wantTypes) {
		t.Fatalf("invoice lines: godo %d, reference %d, want %d (product + payment term)", len(gLines), len(oLines), len(wantTypes))
	}
	gDebits, gCredits, oDebits, oCredits := 0.0, 0.0, 0.0, 0.0
	for i, wantType := range wantTypes {
		g, o := gLines[i], oLines[i]
		if g["display_type"] != wantType || o["display_type"] != wantType {
			t.Errorf("invoice line %d display_type: godo %v, reference %v, want %s", i, g["display_type"], o["display_type"], wantType)
			continue
		}
		for _, field := range []string{"debit", "credit", "balance", "quantity", "price_unit"} {
			gv, gok := numericFrom(g[field])
			ov, ook := numericFrom(o[field])
			if !gok || !ook || gv != ov {
				t.Errorf("invoice %s line %s diverges: godo %v, reference %v", wantType, field, g[field], o[field])
			}
			switch field {
			case "debit":
				gDebits += gv
				oDebits += ov
			case "credit":
				gCredits += gv
				oCredits += ov
			}
		}
	}
	if gDebits != gCredits {
		t.Errorf("godo invoice does not balance: debits %v != credits %v", gDebits, gCredits)
	}
	if oDebits != oCredits {
		t.Errorf("reference invoice does not balance: debits %v != credits %v", oDebits, oCredits)
	}
	// The product line references the order line's product; the payment-term
	// line references none on either side.
	if m2oIDOrZero(gLines[0]["product_id"]) != gProduct || m2oIDOrZero(oLines[0]["product_id"]) != oProduct {
		t.Errorf("invoice line product: godo %v (want %d), reference %v (want %d)", gLines[0]["product_id"], gProduct, oLines[0]["product_id"], oProduct)
	}
	if pid := m2oIDOrZero(gLines[1]["product_id"]); pid != 0 {
		t.Errorf("godo payment-term line carries product %d, want none", pid)
	}
	if pid := m2oIDOrZero(oLines[1]["product_id"]); pid != 0 {
		t.Errorf("reference payment-term line carries product %d, want none", pid)
	}
	// The product line credits the income account; the payment-term line
	// debits the receivable account. godo's older-generation internal_type
	// values are normalised onto the reference's Odoo 18 account_type names.
	if got := h.godoAccountRole(t, gLines[0]["account_id"]); got != "income" {
		t.Errorf("godo product line account internal_type = %q, want income", got)
	}
	if got := h.odooAccountRole(t, oLines[0]["account_id"]); got != "income" {
		t.Errorf("reference product line account_type = %q, want income", got)
	}
	if got := h.godoAccountRole(t, gLines[1]["account_id"]); got != "asset_receivable" {
		t.Errorf("godo payment-term line account internal_type = %q, want receivable", got)
	}
	if got := h.odooAccountRole(t, oLines[1]["account_id"]); got != "asset_receivable" {
		t.Errorf("reference payment-term line account_type = %q, want asset_receivable", got)
	}
	t.Logf("equivalent: draft invoice carries the product line plus the receivable payment_term line and balances on both systems")
	h.compareInvoiceLineState(t, "invoiced order", gLine, oLine, 2, "invoiced")

	// Step 3: nothing is left to invoice, so a second wizard is refused on both
	// systems rather than invoicing the order twice.
	gWizard2 := h.godoCreateModel(t, "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_id": gOrder, "advance_payment_method": "delivered",
	})
	_, gClass, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizard2}}, nil)
	if err != nil {
		t.Fatalf("godo second create_invoices transport failure: %v", err)
	}
	var oClass *rpcErrorClass
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext); err != nil {
		t.Fatalf("reference second wizard create transport failure: %v", err)
	} else if class != nil {
		oClass = class
	} else {
		_, oClass, err = h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{firstID(raw)}}, odooContext)
		if err != nil {
			t.Fatalf("reference second create_invoices transport failure: %v", err)
		}
	}
	if oClass == nil || oClass.Name != userErrorClass {
		t.Fatalf("reference second invoice: class %+v, want %s", oClass, userErrorClass)
	}
	if gClass == nil || gClass.Name != oClass.Name {
		t.Fatalf("second invoice: godo class %+v, want %s like the reference", gClass, oClass.Name)
	}
	if n := len(h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, []interface{}{"id"}, 10, "id asc")); n != 1 {
		t.Errorf("godo invoices after the refused second call = %d, want 1", n)
	}
	t.Logf("equivalent: a fully invoiced order refuses a second invoice with %s on both systems", oClass.Name)

	// Step 4: cancelling the confirmed order first cancels its draft invoices
	// (the reference's _action_cancel filters self.invoice_ids to draft and
	// calls button_cancel), then writes state 'cancel'. The cancelled invoice's
	// quantity drops out of the order line's qty_invoiced, so the line goes back
	// to 'no' / 0. godo had no account.move.button_cancel at all before this
	// slice.
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("godo sale.order action_cancel: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("reference sale.order action_cancel: %v %+v", err, class)
	}
	gInvoiceState, _ := h.godoRecordField(t, "account.move", gInvoices[0], "state").(string)
	oInvoiceState, _ := h.odooRecordField(t, "account.move", oInvoices[0], "state").(string)
	if oInvoiceState != "cancel" {
		t.Fatalf("reference invoice after cancelling the order is %q, want cancel", oInvoiceState)
	}
	if gInvoiceState != oInvoiceState {
		t.Errorf("cancelled order invoice state diverges: godo %q, reference %q", gInvoiceState, oInvoiceState)
	}
	gOrderState, _ := h.godoRecordField(t, "sale.order", gOrder, "state").(string)
	oOrderState, _ := h.odooRecordField(t, "sale.order", oOrder, "state").(string)
	if oOrderState != "cancel" || gOrderState != oOrderState {
		t.Errorf("order state after cancel: godo %q, reference %q, want cancel on both", gOrderState, oOrderState)
	}
	// A posted invoice is never selected by the draft-only filter, so it and the
	// quantity it invoiced stay untouched. godo has no posting flow, so the
	// posted side is only reachable through the filter itself; the draft
	// invoice's quantity is what this step observes leaving qty_invoiced.
	h.compareInvoiceLineState(t, "cancelled order", gLine, oLine, 0, "no")

	// The registered account.move.button_cancel keeps the reference's guard: a
	// move that is no longer a draft is refused with the same UserError class.
	// godo had no button_cancel at all before this slice.
	_, gBtnClass, err := h.godoExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{gInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("godo account.move button_cancel transport failure: %v", err)
	}
	_, oBtnClass, err := h.odooExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{oInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("reference account.move button_cancel transport failure: %v", err)
	}
	if oBtnClass == nil || oBtnClass.Name != userErrorClass {
		t.Fatalf("reference button_cancel on a cancelled invoice: class %+v, want %s", oBtnClass, userErrorClass)
	}
	if gBtnClass == nil || gBtnClass.Name != oBtnClass.Name {
		t.Errorf("button_cancel on a cancelled invoice: godo class %+v, want %s like the reference", gBtnClass, oBtnClass.Name)
	}
	t.Logf("equivalent: cancelling an order cancels its draft invoice, clears qty_invoiced / invoice_status, and button_cancel refuses a non-draft on both systems")
}

// compareInvoiceLineState asserts an order line's qty_invoiced and
// invoice_status on both systems.
func (h *diffHarness) compareInvoiceLineState(t *testing.T, step string, gLine, oLine int64, wantQty float64, wantStatus string) {
	t.Helper()
	gQty, _ := numericFrom(h.godoRecordField(t, "sale.order.line", gLine, "qty_invoiced"))
	oQty, _ := numericFrom(h.odooRecordField(t, "sale.order.line", oLine, "qty_invoiced"))
	gStatus := h.godoRecordField(t, "sale.order.line", gLine, "invoice_status")
	oStatus := h.odooRecordField(t, "sale.order.line", oLine, "invoice_status")
	if oQty != wantQty || oStatus != wantStatus {
		t.Fatalf("reference %s: qty_invoiced %v invoice_status %v, want %v / %s", step, oQty, oStatus, wantQty, wantStatus)
	}
	if gQty != oQty || gStatus != oStatus {
		t.Errorf("%s diverges: godo qty_invoiced %v invoice_status %v, reference %v / %v", step, gQty, gStatus, oQty, oStatus)
	}
}

// godoInvoiceLineIDs lists a godo invoice's lines, optionally only the product
// lines.
func (h *diffHarness) godoInvoiceLineIDs(t *testing.T, moveID int64, productOnly bool) []interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", moveID}}
	if productOnly {
		domain = append(domain, []interface{}{"display_type", "=", "product"})
	}
	ids := []interface{}{}
	for _, row := range h.godoSearchRecords(t, "account.move.line", domain, []interface{}{"id"}, 100, "id asc") {
		ids = append(ids, asInt64(row["id"]))
	}
	return ids
}

// godoAccountRole reads the account a move line points at and normalises its
// older-generation internal_type (receivable/income) onto the reference's Odoo
// 18 account_type names.
func (h *diffHarness) godoAccountRole(t *testing.T, accountCell interface{}) string {
	t.Helper()
	id := m2oIDOrZero(accountCell)
	if id == 0 {
		return ""
	}
	value, _ := h.godoRecordField(t, "account.account", id, "internal_type").(string)
	if value == "receivable" {
		return "asset_receivable"
	}
	return value
}

// odooAccountRole reads the account_type of the account a reference move line
// points at.
func (h *diffHarness) odooAccountRole(t *testing.T, accountCell interface{}) string {
	t.Helper()
	id := m2oIDOrZero(accountCell)
	if id == 0 {
		return ""
	}
	value, _ := h.odooRecordField(t, "account.account", id, "account_type").(string)
	return value
}
