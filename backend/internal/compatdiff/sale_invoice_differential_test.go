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
// Services keep the scenario free of stock moves, and the reference line's
// default tax is cleared as TestSaleLifecycleDifferential does, because godo
// has no account.tax. godo's wizard takes its order in sale_order_id where the
// reference reads the call context's active_ids (recorded divergence), and the
// reference's balancing payment_term line is a separate follow-up.
func TestSaleInvoiceDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.advance.payment.inv") || !h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose sale.advance.payment.inv and account.move; skipping sale invoice differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-SaleInvoice-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-SaleInvoice-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, gOrder, gLine, gAccount, gJournal int64
		oPartner, oProduct, oOrder, oLine                     int64
		gInvoices, oInvoices                                  []int64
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
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}, {"account.journal", gJournal}, {"account.account", gAccount}} {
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
	// journal pointing at it, which create_invoices uses for the product lines.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7" + suffix[len(suffix)-6:], "name": seedPrefix + " Product Sales " + suffix,
		})
		gJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Customer Invoices " + suffix, "code": "Z" + suffix[len(suffix)-4:],
			"type": "sale", "default_account_id": gAccount,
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

	// Step 2: one product line carrying the order line's product, quantity and
	// unit price on both systems.
	gLines := h.godoSearchRecords(t, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", gInvoices[0]}, []interface{}{"display_type", "=", "product"}},
		[]interface{}{"product_id", "quantity", "price_unit"}, 10, "id asc")
	var oLines []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"move_id", "=", oInvoices[0]}, []interface{}{"display_type", "=", "product"}}},
		map[string]interface{}{"fields": []interface{}{"product_id", "quantity", "price_unit"}}, &oLines); err != nil {
		t.Fatalf("reference search_read account.move.line: %v", err)
	}
	if len(gLines) != 1 || len(oLines) != 1 {
		t.Fatalf("invoice product lines: godo %d, reference %d, want 1 each", len(gLines), len(oLines))
	}
	if m2oIDOrZero(gLines[0]["product_id"]) != gProduct || m2oIDOrZero(oLines[0]["product_id"]) != oProduct {
		t.Errorf("invoice line product: godo %v (want %d), reference %v (want %d)", gLines[0]["product_id"], gProduct, oLines[0]["product_id"], oProduct)
	}
	for _, field := range []string{"quantity", "price_unit"} {
		gv, _ := numericFrom(gLines[0][field])
		ov, _ := numericFrom(oLines[0][field])
		if gv != ov {
			t.Errorf("invoice line %s diverges: godo %v, reference %v", field, gLines[0][field], oLines[0][field])
		}
	}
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
