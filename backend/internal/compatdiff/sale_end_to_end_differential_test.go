package compatdiff

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"
)

// TestSaleEndToEndDifferential runs APP-SALE-001c: ONE quotation-to-order-to-
// delivery-to-invoice scenario end to end on both godo and the pinned Odoo
// reference, comparing at each step, so the capability criterion is met by a
// single run rather than by separate fixtures.
//
// Each side drives its own ids through its own workflow: a ZQ7 partner and a
// storable product, a quotation with one line, action_confirm and the outgoing
// transfer it launches, button_validate and qty_delivered, the side's own
// sale.advance.payment.inv create_invoices wizard and the draft invoice's
// lines, action_post and the invoice name form, then the delivery-derived
// fields the recent slices added -- sale.order.effective_date (min date_done
// over the order's done customer transfers, a7ad0f0) and the invoice's
// delivery_date and invoice_incoterm_id/incoterm_location (255a48b, 9ab9c3a).
//
// The order carries a FOB incoterm and a location, so those fields have a value
// to propagate. The reference line's default tax is cleared -- this scenario's
// godo line carries no tax, so leaving the reference's would make amount_total
// incomparable -- which isolates the arithmetic both systems share, exactly as
// TestSaleLifecycleDifferential does. (godo does register account.tax, from
// ACC-TAX-001/7402747; it is simply not on this line.)
//
// A step that genuinely diverges is recorded in the MATRIX evidence and in the
// log rather than asserted away; the assertions here are the ones the four
// underlying fixtures already pin.
func TestSaleEndToEndDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	for _, model := range []string{
		"sale.order", "sale.order.line", "stock.picking", "stock.move",
		"sale.advance.payment.inv", "account.move", "account.incoterms",
	} {
		if !h.godoHasModel(t, model) {
			t.Skipf("godo does not expose %s; skipping sale end-to-end differential", model)
		}
	}
	if !h.odooModelInstalled("sale.order") || !h.odooModelInstalled("stock.picking") || !h.odooModelInstalled("account.move") {
		t.Skip("pinned reference does not install sale.order/stock.picking/account.move; skipping sale end-to-end differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-E2E-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-E2E-Product-%s", seedPrefix, suffix)
	location := fmt.Sprintf("%s E2E Incoterm Location %s", seedPrefix, suffix)

	incotermID := func(side, code string) int64 {
		ids := h.searchIDsModel(t, side, "account.incoterms", []interface{}{[]interface{}{"code", "=", code}})
		if len(ids) != 1 {
			t.Fatalf("%s account.incoterms %s rows = %d, want 1", side, code, len(ids))
		}
		return ids[0]
	}
	gFob, oFob := incotermID("godo", "FOB"), incotermID("reference", "FOB")

	var (
		gPartner, oPartner             int64
		gProduct, oProduct             int64
		gOrder, oOrder                 int64
		gLine, oLine                   int64
		gWizard, oWizard               int64
		gInvoice, oInvoice             int64
		gPicking, oPicking             int64
		gOrderName, oOrderName         string
		gSeededAccount, gSeededJournal int64
		gSeededReceivable              int64
	)
	t.Cleanup(func() {
		// The main request context may be past its deadline by the time
		// cleanups run, so use a fresh one to actually remove the records.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		// Invoices: a posted move must go back to draft before its lines and
		// the move itself can be removed on either side.
		if gInvoice != 0 {
			h.godoExecuteKW(t, "account.move", "action_draft", []interface{}{[]interface{}{gInvoice}}, nil)
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, gInvoice, false)}, nil)
			h.godoDeleteModel(t, "account.move", gInvoice)
		}
		h.resetAndDeleteSubtotalMove(t, "reference", oInvoice)
		if gWizard != 0 {
			h.godoDeleteModel(t, "sale.advance.payment.inv", gWizard)
		}

		directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, directCancel)
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}}, directCancel)
		}
		// Drop the open transfers. The done transfer cannot be unlinked: on the
		// reference its moves are done, and godo mirrors that refusal. It stays
		// behind prefixed ZQ7 and is logged rather than deleted blind through
		// SQL.
		if gOrderName != "" {
			for _, p := range h.godoSearchRecords(t, "stock.picking",
				[]interface{}{[]interface{}{"origin", "=", gOrderName}}, []interface{}{"id", "state"}, 10, "id asc") {
				if state, _ := p["state"].(string); state == "done" {
					h.logf("godo done transfer %v (ZQ7) left in the stock ledger: a done move cannot be unlinked", p["id"])
					continue
				}
				h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if oOrderName != "" {
			for _, p := range h.odooSaleDeliveries(t, oOrderName) {
				if state, _ := p["state"].(string); state == "done" {
					h.logf("reference done transfer %v (ZQ7) left in the stock ledger: a done move cannot be unlinked", p["id"])
					continue
				}
				h.odooUnlinkModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}} {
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
		// The product cannot be unlinked: the completed transfer's moves pin it
		// on both sides, so it is archived, the established cleanup for a
		// completed delivery.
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
		for _, record := range []struct {
			model string
			id    int64
		}{{"account.journal", gSeededJournal}, {"account.account", gSeededAccount}, {"account.account", gSeededReceivable}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it, and a receivable account for the invoice's
	// balancing payment_term line, exactly as TestSaleInvoiceDifferential does.
	// The reference chart is never touched.
	gAccount := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	h.godoSaleJournalOrCreate(t, suffix, gAccount, &gSeededJournal)
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gSeededReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " E2E Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct, _ = h.godoCreateStorableProduct(t, productName)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "is_storable": true})

	// The reference line carries its default 15% tax unless cleared, while this
	// scenario's godo line carries none, so the reference tax is cleared to keep
	// amount_total on the arithmetic both systems share. godo does have
	// account.tax (ACC-TAX-001/7402747); this line just does not use it. Odoo 18
	// names the line field tax_id.
	noReferenceTax := []interface{}{[]interface{}{6, 0, []interface{}{}}}

	// --- Step 1: quotation -------------------------------------------------
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": gPartner, "incoterm": gFob, "incoterm_location": location,
	})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "incoterm": oFob, "incoterm_location": location,
	})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
		"tax_id": noReferenceTax,
	})

	gDraft := h.rpcReadFields(t, true, "sale.order", gOrder, "state", "name", "amount_total")
	oDraft := h.rpcReadFields(t, false, "sale.order", oOrder, "state", "name", "amount_total")
	h.compareStringField(t, "draft quotation state", gDraft["state"], oDraft["state"])
	h.compareOrderNameForm(t, gDraft["name"], oDraft["name"])
	h.compareNumericField(t, "draft quotation amount_total", gDraft["amount_total"], oDraft["amount_total"])
	h.logf("equivalent: step 1 quotation draft (one line, amount_total %v) on both systems", gDraft["amount_total"])

	// --- Step 2: action_confirm and the launched outgoing transfer ---------
	h.godoConfirm(t, gOrder)
	h.odooConfirm(t, oOrder)

	gConfirmed := h.rpcReadFields(t, true, "sale.order", gOrder, "state", "name")
	oConfirmed := h.rpcReadFields(t, false, "sale.order", oOrder, "state", "name")
	h.compareStringField(t, "confirmed order state", gConfirmed["state"], oConfirmed["state"])
	h.compareOrderNameForm(t, gConfirmed["name"], oConfirmed["name"])
	gOrderName, _ = gConfirmed["name"].(string)
	oOrderName, _ = oConfirmed["name"].(string)

	gPickings := h.godoSaleDeliveries(t, gOrderName)
	oPickings := h.odooSaleDeliveries(t, oOrderName)
	if len(gPickings) != 1 || len(oPickings) != 1 {
		t.Fatalf("transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPickings), len(oPickings))
	}
	gPicking, oPicking = asInt64(gPickings[0]["id"]), asInt64(oPickings[0]["id"])
	h.compareReceiptState(t, "sale.order action_confirm", gPicking, oPicking, "confirmed")
	h.compareMoveStates(t, "sale.order action_confirm", gPicking, oPicking, []string{"confirmed"})

	if got, want := m2oIDOrZero(gPickings[0]["partner_id"]), gPartner; got != want {
		t.Errorf("godo transfer partner = %d, want the order partner %d", got, want)
	}
	if got, want := m2oIDOrZero(oPickings[0]["partner_id"]), oPartner; got != want {
		t.Errorf("reference transfer partner = %d, want the order partner %d", got, want)
	}
	gOp := h.godoRecordField(t, "stock.picking.type", m2oIDOrZero(gPickings[0]["picking_type_id"]), "code")
	oOp := h.odooRecordField(t, "stock.picking.type", m2oIDOrZero(oPickings[0]["picking_type_id"]), "code")
	if gOp != "outgoing" || oOp != "outgoing" {
		t.Errorf("transfer operation type: godo %v, reference %v, want outgoing on both", gOp, oOp)
	}
	for _, loc := range []struct {
		field, usage string
	}{{"location_id", "internal"}, {"location_dest_id", "customer"}} {
		gUsage := h.godoRecordField(t, "stock.location", m2oIDOrZero(gPickings[0][loc.field]), "usage")
		oUsage := h.odooRecordField(t, "stock.location", m2oIDOrZero(oPickings[0][loc.field]), "usage")
		if gUsage != loc.usage || oUsage != loc.usage {
			t.Errorf("transfer %s usage: godo %v, reference %v, want %s on both", loc.field, gUsage, oUsage, loc.usage)
		}
	}
	h.compareSaleLineQtyDelivered(t, "confirmed order before delivery", gLine, oLine, 0)
	h.logf("equivalent: step 2 action_confirm -> state %q and one confirmed outgoing transfer", gConfirmed["state"])

	// --- Step 3: validate the delivery and read qty_delivered --------------
	// Nothing is on hand, so both systems encode the delivered quantity on the
	// move first, which is what the transfer form and the reference's
	// _set_quantity_done do.
	gMove := h.firstMoveID(t, "godo", gPicking)
	oMove := h.firstMoveID(t, "reference", oPicking)
	h.writeModelRPC(t, "godo", "stock.move", gMove, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oMove, map[string]interface{}{"quantity": 2.0})
	h.runPickingMethod(t, "stock.picking", "button_validate", gPicking, oPicking)
	h.compareReceiptState(t, "sale delivery button_validate", gPicking, oPicking, "done")
	h.compareMoveStates(t, "sale delivery button_validate", gPicking, oPicking, []string{"done"})
	h.compareSaleLineQtyDelivered(t, "sale delivery button_validate", gLine, oLine, 2)
	h.logf("equivalent: step 3 button_validate -> transfer done and qty_delivered 2")

	// --- Step 4: each side's own create_invoices wizard -------------------
	gWizard = h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}}, "advance_payment_method": "delivered",
	})
	h.godoExecuteKWRequired(t, "sale.advance.payment.inv", "create_invoices", gWizard)

	odooContext := map[string]interface{}{"context": map[string]interface{}{
		"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
	} else {
		oWizard = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
		[]interface{}{[]interface{}{oWizard}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices: %v %+v", err, class)
	}

	headerFields := []interface{}{"id", "move_type", "state", "partner_id", "invoice_origin", "amount_untaxed", "amount_total"}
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
	h.compareNumericField(t, "draft invoice amount_untaxed", gMoves[0]["amount_untaxed"], oMoves[0]["amount_untaxed"])
	h.compareNumericField(t, "draft invoice amount_total", gMoves[0]["amount_total"], oMoves[0]["amount_total"])

	gLineIDs := h.godoInvoiceLineIDs(t, gInvoice, false)
	oLineIDs := h.odooInvoiceLineIDs(t, oInvoice, false)
	wantTypes := []string{"product", "payment_term"}
	if len(gLineIDs) != len(wantTypes) || len(oLineIDs) != len(wantTypes) {
		t.Fatalf("draft invoice lines: godo %d, reference %d, want %d (product + payment term)",
			len(gLineIDs), len(oLineIDs), len(wantTypes))
	}
	for i, wantType := range wantTypes {
		gID, oID := asInt64(gLineIDs[i]), asInt64(oLineIDs[i])
		gType, _ := h.godoRecordField(t, "account.move.line", gID, "display_type").(string)
		oType, _ := h.odooRecordField(t, "account.move.line", oID, "display_type").(string)
		if gType != wantType || oType != wantType {
			t.Errorf("draft invoice line %d display_type: godo %q, reference %q, want %q", i, gType, oType, wantType)
			continue
		}
		for _, field := range []string{"quantity", "price_unit", "debit", "credit", "balance"} {
			gv, _ := numericFrom(h.godoRecordField(t, "account.move.line", gID, field))
			ov, _ := numericFrom(h.odooRecordField(t, "account.move.line", oID, field))
			if gv != ov {
				t.Errorf("draft invoice %s line %s diverges: godo %v, reference %v", wantType, field, gv, ov)
			}
		}
	}
	if got := m2oIDOrZero(h.godoRecordField(t, "account.move.line", asInt64(gLineIDs[0]), "product_id")); got != gProduct {
		t.Errorf("godo draft invoice product line product = %d, want the order line product %d", got, gProduct)
	}
	if got := m2oIDOrZero(h.odooRecordField(t, "account.move.line", asInt64(oLineIDs[0]), "product_id")); got != oProduct {
		t.Errorf("reference draft invoice product line product = %d, want the order line product %d", got, oProduct)
	}
	if got := h.godoAccountRole(t, h.godoRecordField(t, "account.move.line", asInt64(gLineIDs[0]), "account_id")); got != "income" {
		t.Errorf("godo draft invoice product line account role = %q, want income", got)
	}
	if got := h.odooAccountRole(t, h.odooRecordField(t, "account.move.line", asInt64(oLineIDs[0]), "account_id")); got != "income" {
		t.Errorf("reference draft invoice product line account role = %q, want income", got)
	}
	if got := h.godoAccountRole(t, h.godoRecordField(t, "account.move.line", asInt64(gLineIDs[1]), "account_id")); got != "asset_receivable" {
		t.Errorf("godo draft invoice payment_term line account role = %q, want asset_receivable", got)
	}
	if got := h.odooAccountRole(t, h.odooRecordField(t, "account.move.line", asInt64(oLineIDs[1]), "account_id")); got != "asset_receivable" {
		t.Errorf("reference draft invoice payment_term line account role = %q, want asset_receivable", got)
	}
	h.compareInvoiceLineState(t, "invoiced order", gLine, oLine, 2, "invoiced")
	h.logf("equivalent: step 4 create_invoices -> one draft out_invoice with %d lines and amount_total %v",
		len(gLineIDs), gMoves[0]["amount_total"])

	// --- Step 5: post the invoice and compare state and name form ----------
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
	h.logf("equivalent: step 5 action_post -> state posted and name form (godo %q, reference %q)", gName, oName)

	// --- Step 6: delivery-derived fields -----------------------------------
	// sale.order.effective_date is the completion date of the order's FIRST
	// completed customer delivery: min(date_done) over its done customer
	// transfers. This order has exactly one, so the stored value must equal
	// that transfer's own date_done on each side.
	gEffective := effectiveDateString(h.godoRecordField(t, "sale.order", gOrder, "effective_date"))
	oEffective := effectiveDateString(h.odooRecordField(t, "sale.order", oOrder, "effective_date"))
	if gEffective == "" {
		t.Fatalf("godo order %d effective_date unset after its delivery completed, want a value", gOrder)
	}
	if oEffective == "" {
		t.Fatalf("reference order %d effective_date unset after its delivery completed, want a value", oOrder)
	}
	gEffectiveTime := parseFlexibleTimestamp(t, "godo", gEffective)
	oEffectiveTime := parseFlexibleTimestamp(t, "reference", oEffective)
	gDone := parseFlexibleTimestamp(t, "godo", fmt.Sprint(h.godoRecordField(t, "stock.picking", gPicking, "date_done")))
	oDone := parseFlexibleTimestamp(t, "reference", fmt.Sprint(h.odooRecordField(t, "stock.picking", oPicking, "date_done")))
	if delta := gEffectiveTime.Sub(gDone); delta.Abs() > 2*time.Second {
		t.Errorf("godo effective_date %s != its transfer date_done %s (delta %s)",
			gEffective, gDone.Format("2006-01-02 15:04:05"), delta)
	}
	if delta := oEffectiveTime.Sub(oDone); delta.Abs() > 2*time.Second {
		t.Errorf("reference effective_date %s != its transfer date_done %s (delta %s)",
			oEffective, oDone.Format("2006-01-02 15:04:05"), delta)
	}
	h.logf("equivalent: step 6a sale.order.effective_date (godo %s, reference %s) equals each side's done transfer date_done",
		gEffective, oEffective)

	// The invoice's delivery_date is the date part of the order's
	// effective_date (effective_date is a Datetime, delivery_date a Date, so it
	// is truncated to the UTC date), and the invoice carries the order's
	// incoterm and location.
	gMoveFields := h.godoMoveFields(t, gInvoice, []string{"delivery_date", "invoice_incoterm_id", "incoterm_location"})
	oMoveFields := h.odooMoveFields(t, oInvoice, []string{"delivery_date", "invoice_incoterm_id", "incoterm_location"})
	gDelivery := effectiveDateString(gMoveFields["delivery_date"])
	oDelivery := effectiveDateString(oMoveFields["delivery_date"])
	if want := gEffectiveTime.UTC().Format("2006-01-02"); gDelivery != want {
		t.Errorf("godo invoice delivery_date = %q, want the date part of its own effective_date %s", gDelivery, want)
	}
	if want := oEffectiveTime.UTC().Format("2006-01-02"); oDelivery != want {
		t.Errorf("reference invoice delivery_date = %q, want the date part of its own effective_date %s", oDelivery, want)
	}
	h.compareStringField(t, "invoice delivery_date", gMoveFields["delivery_date"], oMoveFields["delivery_date"])
	h.logf("equivalent: step 6b account.move.delivery_date (godo %s, reference %s) is the date part of effective_date",
		gDelivery, oDelivery)

	gIncCode := ""
	if id := m2oIDOrZero(gMoveFields["invoice_incoterm_id"]); id != 0 {
		gIncCode, _ = h.godoRecordField(t, "account.incoterms", id, "code").(string)
	}
	oIncCode := ""
	if id := m2oIDOrZero(oMoveFields["invoice_incoterm_id"]); id != 0 {
		oIncCode, _ = h.odooRecordField(t, "account.incoterms", id, "code").(string)
	}
	if gIncCode != "FOB" || oIncCode != "FOB" {
		t.Errorf("invoice invoice_incoterm_id: godo %q, reference %q, want the order's FOB on both", gIncCode, oIncCode)
	}
	h.compareStringField(t, "invoice incoterm_location", gMoveFields["incoterm_location"], oMoveFields["incoterm_location"])
	if got, _ := gMoveFields["incoterm_location"].(string); got != location {
		t.Errorf("godo invoice incoterm_location = %q, want the order's %q", got, location)
	}
	h.logf("equivalent: step 6c invoice carries the order's incoterm (FOB) and location %q", location)

	h.logf("equivalent: one order carried through quotation, order, delivery and invoice end to end on both systems")
}

// compareSaleLineQtyDelivered asserts the reference line's qty_delivered equals
// want and godo matches it.
func (h *diffHarness) compareSaleLineQtyDelivered(t *testing.T, step string, gLine, oLine int64, want float64) {
	t.Helper()
	gQty, _ := numericFrom(h.godoRecordField(t, "sale.order.line", gLine, "qty_delivered"))
	oQty, _ := numericFrom(h.odooRecordField(t, "sale.order.line", oLine, "qty_delivered"))
	if oQty != want {
		t.Fatalf("reference sale.order.line qty_delivered after %s = %v, want %v", step, oQty, want)
	}
	if gQty != oQty {
		t.Fatalf("sale.order.line qty_delivered after %s diverges: godo %v != reference %v", step, gQty, oQty)
	}
	h.logf("equivalent: sale.order.line qty_delivered after %s -> %v on both systems", step, gQty)
}
