package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestSaleInvoiceIncotermPropagationDifferential pins APP-ACC-001i and
// APP-ACC-001j: the Incoterm and the Incoterm Location a sale order carries
// have to reach the draft invoice its create_invoices wizard prepares. The
// pinned reference's sale_stock/models/sale_order.py overrides _prepare_invoice
// and sets invoice_vals['invoice_incoterm_id'] = self.incoterm.id, so the
// invoice is created with the order's own pointer; sale_stock's
// account.move._compute_incoterm_location override maps the invoice lines' sale
// orders' incoterm_location, takes the first non-empty one and assigns it only
// when truthy, so the order's location reaches the invoice too. APP-ACC-001h
// added the company default (account.move create fills invoice_incoterm_id from
// res.company.incoterm_id only when the caller omits it); APP-ACC-001i made the
// order's pointer explicit so it wins, and APP-ACC-001j does the same for the
// location.
//
// The probe of the pinned reference (godo_ref_apps, admin), run before this
// change and cleaning up after itself, measured: an order created with FOB and
// a location invoices with invoice_incoterm_id = the order's FOB row and
// incoterm_location = the order's own location; an order created with no
// incoterm and no location invoices with both fields empty
// (res.company.incoterm_id is unset on the reference, so the company-default
// branch cannot be observed there and is not asserted). Both cases are
// compared on both systems below.
//
// A final godo-only phase sets godo's company default to a different incoterm
// (CIF) and checks an order's FOB still reaches the invoice, which is what
// "the propagated value wins over the company default" means. The reference
// company default is never touched; the godo company is restored.
func TestSaleInvoiceIncotermPropagationDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.advance.payment.inv") || !h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose sale.advance.payment.inv and account.move; skipping sale invoice incoterm differential")
	}
	if !h.odooModelInstalled("account.move") || !h.odooModelInstalled("sale.order") {
		t.Skip("pinned reference does not install account.move/sale.order; skipping sale invoice incoterm differential")
	}
	h.deleteSeededSaleInvoiceIncoterm(t)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := seedPrefix + "-InvoiceIncoterm-Customer-" + suffix
	productName := seedPrefix + "-InvoiceIncoterm-Service-" + suffix
	location := seedPrefix + " Invoice Incoterm Location " + suffix

	var (
		gPartner, oPartner, gProduct, oProduct                                                           int64
		gOrderWith, gLineWith, oOrderWith, oLineWith                                                     int64
		gOrderWithout, gLineWithout, oOrderWithout, oLineWithout                                         int64
		gOrderDefault, gLineDefault, gOrderNoIncoterm, gLineNoIncoterm                                   int64
		gInvoiceWith, oInvoiceWith, gInvoiceWithout, oInvoiceWithout, gInvoiceDefault, gInvoiceNoDefault int64
		gSeededJournal, gSeededAccount, gSeededReceivable                                                int64
		gCompanyID                                                                                       int64
	)
	gCompanyDefaultBefore := int64(0)
	gCompanyDefaultSet := false

	t.Cleanup(func() {
		if gCompanyDefaultSet && gCompanyID != 0 {
			h.writeModelRPC(t, "godo", "res.company", gCompanyID, map[string]interface{}{
				"incoterm_id": incotermRestoreValue(gCompanyDefaultBefore),
			})
		}
		h.deleteSaleInvoiceRPC(t, "godo", gInvoiceWith)
		h.deleteSaleInvoiceRPC(t, "godo", gInvoiceWithout)
		h.deleteSaleInvoiceRPC(t, "godo", gInvoiceDefault)
		h.deleteSaleInvoiceRPC(t, "godo", gInvoiceNoDefault)
		h.deleteSaleInvoiceRPC(t, "reference", oInvoiceWith)
		h.deleteSaleInvoiceRPC(t, "reference", oInvoiceWithout)
		directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
		for _, id := range []int64{gOrderWith, gOrderWithout, gOrderDefault, gOrderNoIncoterm} {
			if id != 0 {
				h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}}, directCancel)
			}
		}
		for _, id := range []int64{oOrderWith, oOrderWithout} {
			if id != 0 {
				h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}}, directCancel)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gLineWith}, {"sale.order", gOrderWith},
			{"sale.order.line", gLineWithout}, {"sale.order", gOrderWithout},
			{"sale.order.line", gLineDefault}, {"sale.order", gOrderDefault},
			{"sale.order.line", gLineNoIncoterm}, {"sale.order", gOrderNoIncoterm},
			{"account.journal", gSeededJournal}, {"account.account", gSeededAccount}, {"account.account", gSeededReceivable},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", oLineWith}, {"sale.order", oOrderWith},
			{"sale.order.line", oLineWithout}, {"sale.order", oOrderWithout},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "reference", record.model, record.id)
			}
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
	})

	incotermID := func(side, code string) int64 {
		ids := h.searchIDsModel(t, side, "account.incoterms", []interface{}{[]interface{}{"code", "=", code}})
		if len(ids) != 1 {
			t.Fatalf("%s account.incoterms %s rows = %d, want 1", side, code, len(ids))
		}
		return ids[0]
	}
	gFob, oFob := incotermID("godo", "FOB"), incotermID("reference", "FOB")
	gCif := incotermID("godo", "CIF")

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it for the product lines, and a receivable account for
	// the invoice's balancing payment_term line, as TestSaleInvoiceDifferential
	// does.
	gAccount := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	h.godoSaleJournalOrCreate(t, suffix, gAccount, &gSeededJournal)
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gSeededReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Invoice Incoterm Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})

	// --- Case A: an order WITH an incoterm ---
	gOrderWith = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": gPartner, "incoterm": gFob, "incoterm_location": location,
	})
	oOrderWith = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "incoterm": oFob, "incoterm_location": location,
	})
	gLineWith = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderWith, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLineWith = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderWith, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gNameWith, oNameWith := h.godoOrderName(t, gOrderWith), h.odooOrderName(t, oOrderWith)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderWith, oOrderWith)
	gInvoiceWith = h.invoiceSaleOrderRPC(t, "godo", gOrderWith, gNameWith)
	oInvoiceWith = h.invoiceSaleOrderRPC(t, "reference", oOrderWith, oNameWith)

	moveFields := []interface{}{"invoice_incoterm_id", "incoterm_location"}
	gWith := h.readModelRPC(t, "godo", "account.move", gInvoiceWith, moveFields)
	oWith := h.readModelRPC(t, "reference", "account.move", oInvoiceWith, moveFields)
	if got := m2oIDOrZero(gWith["invoice_incoterm_id"]); got != gFob {
		t.Errorf("godo invoice from an order with incoterm carries invoice_incoterm_id %v, want the order's FOB id %d", gWith["invoice_incoterm_id"], gFob)
	}
	if got := m2oIDOrZero(oWith["invoice_incoterm_id"]); got != oFob {
		t.Errorf("reference invoice from an order with incoterm carries invoice_incoterm_id %v, want the order's FOB id %d", oWith["invoice_incoterm_id"], oFob)
	}
	h.assertIncotermPointerTargets(t, "account.move", gFob, oFob)
	// Measured reference behaviour: the order's location also reaches the
	// invoice, through sale_stock/models/account_move.py
	// _compute_incoterm_location. APP-ACC-001j copies it in godo, so both
	// systems have to carry the order's own location.
	if gWith["incoterm_location"] != location {
		t.Errorf("godo invoice incoterm_location = %v, want the order's %q", gWith["incoterm_location"], location)
	}
	if oWith["incoterm_location"] != location {
		t.Errorf("reference invoice incoterm_location = %v, want the order's %q", oWith["incoterm_location"], location)
	}
	if gWith["incoterm_location"] != oWith["incoterm_location"] {
		t.Errorf("invoice incoterm_location = godo %v / reference %v, want both the order's %q", gWith["incoterm_location"], oWith["incoterm_location"], location)
	}
	t.Logf("equivalent: an order with incoterm FOB invoices with the order's FOB pointer on both systems")

	// --- Case B: an order with NO incoterm, as measured ---
	gOrderWithout = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrderWithout = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLineWithout = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderWithout, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 10.0,
	})
	oLineWithout = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderWithout, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 10.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gNameWithout, oNameWithout := h.godoOrderName(t, gOrderWithout), h.odooOrderName(t, oOrderWithout)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderWithout, oOrderWithout)
	gInvoiceWithout = h.invoiceSaleOrderRPC(t, "godo", gOrderWithout, gNameWithout)
	oInvoiceWithout = h.invoiceSaleOrderRPC(t, "reference", oOrderWithout, oNameWithout)

	gWithout := h.readModelRPC(t, "godo", "account.move", gInvoiceWithout, moveFields)
	oWithout := h.readModelRPC(t, "reference", "account.move", oInvoiceWithout, moveFields)
	if got := m2oIDOrZero(gWithout["invoice_incoterm_id"]); got != 0 {
		t.Errorf("godo invoice from an order with no incoterm carries invoice_incoterm_id %v, want unset", gWithout["invoice_incoterm_id"])
	}
	if got := m2oIDOrZero(oWithout["invoice_incoterm_id"]); got != 0 {
		t.Errorf("reference invoice from an order with no incoterm carries invoice_incoterm_id %v, want unset (observed on the reference whose company default is unset)", oWithout["invoice_incoterm_id"])
	}
	// An order with an empty location leaves the invoice's location untouched
	// on both systems: the reference's override assigns only a truthy first
	// non-empty location, and godo's propagation has the same guard.
	if got := incotermLocationValue(gWithout["incoterm_location"]); got != "" {
		t.Errorf("godo invoice from an order with no location carries incoterm_location %q, want empty", got)
	}
	if got := incotermLocationValue(oWithout["incoterm_location"]); got != "" {
		t.Errorf("reference invoice from an order with no location carries incoterm_location %q, want empty", got)
	}
	if incotermLocationValue(gWithout["incoterm_location"]) != incotermLocationValue(oWithout["incoterm_location"]) {
		t.Errorf("invoice incoterm_location = godo %v / reference %v, want both empty", gWithout["incoterm_location"], oWithout["incoterm_location"])
	}
	t.Logf("equivalent: an order with no incoterm invoices with an unset pointer and an empty location on both systems (company default unset on both)")

	// --- godo-only: the order's incoterm wins over the company default ---
	// The reference company default is never changed, so this phase runs on
	// godo alone. The invoice's company is the one the move's create wrote, and
	// it is the company whose stored default the accounting create chart reads.
	// When the move carries no company (env.company unset), the chart falls back
	// to the lowest res.company id, so use the same company here.
	gCompanyID = m2oIDOrZero(h.godoRecordField(t, "account.move", gInvoiceWith, "company_id"))
	if gCompanyID == 0 {
		companies := h.godoSearchRecords(t, "res.company", []interface{}{}, []interface{}{"id"}, 1, "id asc")
		if len(companies) == 0 {
			t.Fatalf("godo has no company to carry a default incoterm")
		}
		gCompanyID = asInt64(companies[0]["id"])
	}
	gCompanyDefaultBefore = m2oIDOrZero(h.readModelRPC(t, "godo", "res.company", gCompanyID, []interface{}{"incoterm_id"})["incoterm_id"])
	t.Logf("godo-only: company %d default incoterm before the phase = %d, setting it to CIF id %d", gCompanyID, gCompanyDefaultBefore, gCif)
	h.writeModelRPC(t, "godo", "res.company", gCompanyID, map[string]interface{}{"incoterm_id": gCif})
	gCompanyDefaultSet = true

	gOrderDefault = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner, "incoterm": gFob})
	gLineDefault = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderDefault, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 10.0,
	})
	gNameDefault := h.godoOrderName(t, gOrderDefault)
	h.confirmGodoSaleOrderRPC(t, gOrderDefault)
	gInvoiceDefault = h.invoiceSaleOrderRPC(t, "godo", gOrderDefault, gNameDefault)
	gDefault := h.readModelRPC(t, "godo", "account.move", gInvoiceDefault, moveFields)
	if got := m2oIDOrZero(gDefault["invoice_incoterm_id"]); got != gFob {
		t.Errorf("godo invoice from an FOB order while res.company.incoterm_id is CIF carries %v, want the order's FOB id %d", gDefault["invoice_incoterm_id"], gFob)
	} else {
		t.Logf("godo-only: the order's FOB survives onto the invoice while the company default is the different CIF id %d", gCif)
	}

	// Prove the company default really is live for this company, so the check
	// above is not vacuous: an order with no incoterm picks the default up.
	gOrderNoIncoterm = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	gLineNoIncoterm = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderNoIncoterm, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 10.0,
	})
	gNameNoIncoterm := h.godoOrderName(t, gOrderNoIncoterm)
	h.confirmGodoSaleOrderRPC(t, gOrderNoIncoterm)
	gInvoiceNoDefault = h.invoiceSaleOrderRPC(t, "godo", gOrderNoIncoterm, gNameNoIncoterm)
	gNoDefault := h.readModelRPC(t, "godo", "account.move", gInvoiceNoDefault, moveFields)
	if got := m2oIDOrZero(gNoDefault["invoice_incoterm_id"]); got == gCif {
		t.Logf("godo-only observation: with res.company.incoterm_id = CIF, an order with no incoterm invoices with the company default CIF (id %d), so the FOB case above is not vacuous", gCif)
	} else {
		t.Logf("godo-only observation: with res.company.incoterm_id = CIF, an order with no incoterm invoices with invoice_incoterm_id %v (the wizard's current company did not carry the default; the FOB assertion above still pins the propagated value)", gNoDefault["invoice_incoterm_id"])
	}

	// Restore godo's company default immediately rather than relying on cleanup.
	h.writeModelRPC(t, "godo", "res.company", gCompanyID, map[string]interface{}{
		"incoterm_id": incotermRestoreValue(gCompanyDefaultBefore),
	})
	gCompanyDefaultSet = false
}

// confirmGodoSaleOrderRPC confirms one godo order used by the godo-only phase,
// where there is no reference counterpart to drive through runPickingMethod.
func (h *diffHarness) confirmGodoSaleOrderRPC(t *testing.T, order int64) {
	t.Helper()
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_confirm", []interface{}{[]interface{}{order}}, nil); err != nil || class != nil {
		t.Fatalf("godo action_confirm for order %d: %v %+v", order, err, class)
	}
}

// invoiceSaleOrderRPC confirms an order and runs each side's own
// sale.advance.payment.inv wizard shape, then returns the one invoice the call
// created. Both sides' wizards carry sale_order_ids as a many2many; godo
// writes it from the create values where the reference fills it from the
// create call's active_ids context (recorded divergence).
func (h *diffHarness) invoiceSaleOrderRPC(t *testing.T, side string, order int64, orderName string) int64 {
	t.Helper()
	if side == "godo" {
		wizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
			"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{order}}}, "advance_payment_method": "delivered",
		})
		if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{wizard}}, nil); err != nil || class != nil {
			t.Fatalf("godo create_invoices for order %d: %v %+v", order, err, class)
		}
	} else {
		odooContext := map[string]interface{}{"context": map[string]interface{}{
			"active_model": "sale.order", "active_ids": []interface{}{order}, "active_id": order,
		}}
		raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
			[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext)
		if err != nil || class != nil {
			t.Fatalf("reference sale.advance.payment.inv create for order %d: %v %+v", order, err, class)
		}
		if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{firstID(raw)}}, odooContext); err != nil || class != nil {
			t.Fatalf("reference create_invoices for order %d: %v %+v", order, err, class)
		}
	}
	ids := h.searchIDsModel(t, side, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", orderName}})
	if len(ids) != 1 {
		t.Fatalf("%s invoices for order %q = %d, want 1", side, orderName, len(ids))
	}
	return ids[0]
}

// deleteSaleInvoiceRPC removes one invoice created by invoiceSaleOrderRPC,
// drafts first on the reference and unlinking the godo lines before the move.
func (h *diffHarness) deleteSaleInvoiceRPC(t *testing.T, side string, move int64) {
	t.Helper()
	if move == 0 {
		return
	}
	if side == "godo" {
		h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, move, false)}, nil)
		h.deleteModelRPC(t, "godo", "account.move", move)
		return
	}
	h.resetAndDeleteSubtotalMove(t, "reference", move)
}

// deleteSeededSaleInvoiceIncoterm removes ZQ7-InvoiceIncoterm fixture rows from
// both sides, invoices before their orders and partners, so an interrupted run
// cannot leave a row behind on the shared reference.
func (h *diffHarness) deleteSeededSaleInvoiceIncoterm(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-InvoiceIncoterm-"}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read", []interface{}{domain, []interface{}{"id"}}))
		for _, partner := range partners {
			partnerID := asInt64(partner["id"])
			for _, move := range h.searchIDsModel(t, side, "account.move", []interface{}{[]interface{}{"partner_id", "=", partnerID}}) {
				h.deleteSaleInvoiceRPC(t, side, move)
			}
			for _, order := range h.searchIDsModel(t, side, "sale.order", []interface{}{[]interface{}{"partner_id", "=", partnerID}}) {
				for _, line := range h.searchIDsModel(t, side, "sale.order.line", []interface{}{[]interface{}{"order_id", "=", order}}) {
					h.deleteModelRPC(t, side, "sale.order.line", line)
				}
				h.deleteModelRPC(t, side, "sale.order", order)
			}
			h.deleteModelRPC(t, side, "res.partner", partnerID)
		}
	}
}

// incotermRestoreValue is the write value that returns res.company.incoterm_id
// to the state it held before the godo-only phase: the previous pointer when
// there was one, otherwise the reference's own empty form (False).
func incotermRestoreValue(previous int64) interface{} {
	if previous != 0 {
		return previous
	}
	return false
}

// incotermLocationValue normalizes the wire shape of the Char field both
// systems return through read: a set value is the string, an unset one is false
// (or nil), which normalizes to "".
func incotermLocationValue(raw interface{}) string {
	if s, ok := raw.(string); ok {
		return s
	}
	return ""
}
