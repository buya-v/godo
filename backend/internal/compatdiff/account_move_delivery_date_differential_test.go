package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestAccountMoveDeliveryDateDifferential pins APP-ACC-001m: account.move.
// delivery_date is the date sale_stock derives from the invoice's sale orders'
// effective_date.
//
// account/models/account_move.py declares delivery_date = fields.Date(
// string='Delivery Date', copy=False, store=True, compute='_compute_delivery_date',
// inverse='_inverse_delivery_date', precompute=True, readonly=False) whose base
// compute body is just `pass`; sale_stock/models/account_move.py overrides it
// with @api.depends('line_ids.sale_line_ids.order_id.effective_date'), mapping
// the invoice lines' sale orders' effective_date, dropping the falsy ones and
// assigning max() only when truthy. sale_stock's sale.order._prepare_invoice
// also writes invoice_vals['delivery_date'] = self.effective_date at creation.
// delivery_date is a Date while effective_date is a Datetime, so a timestamp is
// truncated to its UTC date part (measured on the reference: effective_date
// 2026-09-17 05:55:38 -> delivery_date 2026-09-17).
//
// The test compares fields_get of account.move.delivery_date on both sides
// (type, label, store), then runs BOTH orders of events on each system:
// deliver-then-invoice (the creation writer) and invoice-then-deliver (the
// recompute writer), and finally an order with no delivery, whose invoice must
// leave delivery_date unset. In each case the invoice's delivery_date is
// compared with the date part of that side's own effective_date and across
// systems, so a UTC-vs-local truncation difference would fail rather than hide.
//
// show_delivery_date, the _inverse_delivery_date write-back, sale.order.
// picking_ids as a computed one2many, returns and the backorder wizard are
// deliberately NOT implemented in this item and stay recorded as open.
func TestAccountMoveDeliveryDateDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.move") || !h.godoHasModel(t, "sale.advance.payment.inv") || !h.godoHasModel(t, "stock.picking") {
		t.Skip("godo does not expose account.move/sale.advance.payment.inv/stock.picking; skipping delivery_date differential")
	}
	if !h.odooModelInstalled("account.move") || !h.odooModelInstalled("sale.order") {
		t.Skip("pinned reference does not install account.move/sale.order; skipping delivery_date differential")
	}
	h.deleteSeededAccountMoveDeliveryDate(t)

	// --- fields_get: the stored surface of the compute ---
	const (
		wantType  = "date"
		wantLabel = "Delivery Date"
	)
	gFields := h.bankStatementFieldSurface(t, "godo", "account.move")
	oFields := h.bankStatementFieldSurface(t, "reference", "account.move")
	gField, gOK := gFields["delivery_date"]
	oField, oOK := oFields["delivery_date"]
	if !gOK {
		t.Fatalf("godo account.move does not declare delivery_date")
	}
	if !oOK {
		t.Fatalf("reference account.move does not declare delivery_date")
	}
	if oType := bankStatementFieldType(oField); oType != wantType {
		t.Errorf("reference account.move.delivery_date type = %q, want %q (the probe's fixed surface moved)", oType, wantType)
	}
	if gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField); gType != oType {
		t.Errorf("account.move.delivery_date type diverges: godo %q != reference %q", gType, oType)
	}
	if gLabel, oLabel := bankStatementFieldString(gField), bankStatementFieldString(oField); gLabel != oLabel || gLabel != wantLabel {
		t.Errorf("account.move.delivery_date label diverges: godo %q reference %q want %q", gLabel, oLabel, wantLabel)
	}
	if gStore, oStore := incotermWiringFieldStore(gField), incotermWiringFieldStore(oField); gStore != oStore || !gStore {
		t.Errorf("account.move.delivery_date store diverges: godo %v reference %v want true", gStore, oStore)
	}
	h.logBankStatementFieldDifference(t, "account.move", gFields, oFields)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-DeliveryDate-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-DeliveryDate-Product-%s", seedPrefix, suffix)

	type orderPair struct {
		gOrder, oOrder, gLine, oLine int64
		gName, oName                 string
		gPick, oPick                 int64
		gInvoice, oInvoice           int64
	}
	var (
		gPartner, oPartner int64
		gProduct, oProduct int64
		gSeededAccount     int64
		gSeededJournal     int64
		gSeededReceivable  int64
		orders             []*orderPair
	)
	t.Cleanup(func() {
		for _, pair := range orders {
			h.deleteSaleInvoiceRPC(t, "godo", pair.gInvoice)
		}
		for _, pair := range orders {
			h.deleteSaleInvoiceRPC(t, "reference", pair.oInvoice)
		}
		directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
		for _, pair := range orders {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{pair.gOrder}}, directCancel)
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{pair.oOrder}}, directCancel)
		}
		// Drop the open transfers; a done transfer cannot be unlinked on either
		// side (the reference refuses, and its done moves reference the product),
		// so it stays in the stock ledger and is logged rather than hidden.
		for _, pair := range orders {
			if pair.gName != "" {
				for _, p := range h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", pair.gName}}, []interface{}{"id", "state"}, 10, "id asc") {
					if state, _ := p["state"].(string); state == "done" {
						h.logf("godo done transfer %v left in the stock ledger (a done move cannot be unlinked)", p["id"])
						continue
					}
					h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
				}
			}
			if pair.oName != "" {
				for _, p := range h.odooSaleDeliveries(t, pair.oName) {
					if state, _ := p["state"].(string); state == "done" {
						h.logf("reference done transfer %v left in the stock ledger (a done move cannot be unlinked)", p["id"])
						continue
					}
					h.odooUnlinkModel(t, "stock.picking", asInt64(p["id"]))
				}
			}
		}
		for _, pair := range orders {
			h.deleteModelRPC(t, "godo", "sale.order.line", pair.gLine)
			h.deleteModelRPC(t, "godo", "sale.order", pair.gOrder)
		}
		for _, pair := range orders {
			h.deleteModelRPC(t, "reference", "sale.order.line", pair.oLine)
			h.deleteModelRPC(t, "reference", "sale.order", pair.oOrder)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"account.journal", gSeededJournal}, {"account.account", gSeededAccount}, {"account.account", gSeededReceivable}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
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

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it, plus a receivable account for the invoice's
	// balancing payment_term line, as the other invoice suites do.
	gAccount := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	h.godoSaleJournalOrCreate(t, suffix, gAccount, &gSeededJournal)
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"internal_type", "in", []interface{}{"receivable", "asset_receivable"}}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gSeededReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZR" + suffix[len(suffix)-6:], "name": seedPrefix + " Delivery Date Receivable " + suffix,
			"internal_type": "receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct, _ = h.godoCreateStorableProduct(t, productName)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "is_storable": true})

	newOrder := func() *orderPair {
		pair := &orderPair{}
		pair.gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
		pair.oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
		pair.gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
			"order_id": pair.gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
		pair.oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
			"order_id": pair.oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
		pair.gName = h.godoOrderName(t, pair.gOrder)
		pair.oName = h.odooOrderName(t, pair.oOrder)
		orders = append(orders, pair)
		return pair
	}

	// confirmOrder confirms the order on both systems.
	confirmOrder := func(pair *orderPair) {
		h.runPickingMethod(t, "sale.order", "action_confirm", pair.gOrder, pair.oOrder)
	}

	// deliver validates the order's single transfer on both systems.
	deliver := func(pair *orderPair) {
		gPickings := h.godoSaleDeliveries(t, pair.gName)
		oPickings := h.odooSaleDeliveries(t, pair.oName)
		if len(gPickings) != 1 || len(oPickings) != 1 {
			t.Fatalf("transfers after action_confirm for %q: godo %d, reference %d, want 1 each", pair.gName, len(gPickings), len(oPickings))
		}
		pair.gPick, pair.oPick = asInt64(gPickings[0]["id"]), asInt64(oPickings[0]["id"])
		gMove := h.firstMoveID(t, "godo", pair.gPick)
		oMove := h.firstMoveID(t, "reference", pair.oPick)
		h.writeModelRPC(t, "godo", "stock.move", gMove, map[string]interface{}{"quantity": 2.0})
		h.writeModelRPC(t, "reference", "stock.move", oMove, map[string]interface{}{"quantity": 2.0})
		h.runPickingMethod(t, "stock.picking", "button_validate", pair.gPick, pair.oPick)
		h.compareReceiptState(t, "sale delivery button_validate", pair.gPick, pair.oPick, "done")
	}

	// confirmAndDeliver confirms the order on both systems, delivers its single
	// transfer and returns the transfer ids.
	confirmAndDeliver := func(pair *orderPair) {
		confirmOrder(pair)
		deliver(pair)
	}

	// assertInvoiceMatchesEffective reads each side's order effective_date and
	// invoice delivery_date and asserts the invoice carries the date part of
	// that order's own effective date, on both systems.
	assertInvoiceMatchesEffective := func(step string, pair *orderPair) {
		gEffective := effectiveDateString(h.godoRecordField(t, "sale.order", pair.gOrder, "effective_date"))
		oEffective := effectiveDateString(h.odooRecordField(t, "sale.order", pair.oOrder, "effective_date"))
		if gEffective == "" || oEffective == "" {
			t.Fatalf("%s: effective_date unset after delivery (godo %q reference %q)", step, gEffective, oEffective)
		}
		wantG := parseFlexibleTimestamp(t, "godo", gEffective).Format("2006-01-02")
		wantO := parseFlexibleTimestamp(t, "reference", oEffective).Format("2006-01-02")
		gMove := h.readModelRPC(t, "godo", "account.move", pair.gInvoice, []interface{}{"delivery_date"})
		oMove := h.readModelRPC(t, "reference", "account.move", pair.oInvoice, []interface{}{"delivery_date"})
		gotG := effectiveDateString(gMove["delivery_date"])
		gotO := effectiveDateString(oMove["delivery_date"])
		if gotG != wantG {
			t.Errorf("%s: godo invoice %d delivery_date = %q, want the date part of its own effective_date %s", step, pair.gInvoice, gotG, wantG)
		}
		if gotO != wantO {
			t.Errorf("%s: reference invoice %d delivery_date = %q, want the date part of its own effective_date %s", step, pair.oInvoice, gotO, wantO)
		}
		if gotG != gotO {
			t.Errorf("%s: delivery_date diverges across systems: godo %q reference %q (effective godo %q reference %q)", step, gotG, gotO, gEffective, oEffective)
		}
		t.Logf("%s: invoice delivery_date matches effective_date date part (godo %s / reference %s)", step, gotG, gotO)
	}

	// --- Case 1: deliver, then invoice (the creation writer) ---
	deliverThenInvoice := newOrder()
	confirmAndDeliver(deliverThenInvoice)
	deliverThenInvoice.gInvoice = h.invoiceSaleOrderRPC(t, "godo", deliverThenInvoice.gOrder, deliverThenInvoice.gName)
	deliverThenInvoice.oInvoice = h.invoiceSaleOrderRPC(t, "reference", deliverThenInvoice.oOrder, deliverThenInvoice.oName)
	assertInvoiceMatchesEffective("deliver-then-invoice", deliverThenInvoice)

	// --- Case 2: invoice, then deliver (the recompute writer) ---
	invoiceThenDeliver := newOrder()
	confirmOrder(invoiceThenDeliver)
	invoiceThenDeliver.gInvoice = h.invoiceSaleOrderRPC(t, "godo", invoiceThenDeliver.gOrder, invoiceThenDeliver.gName)
	invoiceThenDeliver.oInvoice = h.invoiceSaleOrderRPC(t, "reference", invoiceThenDeliver.oOrder, invoiceThenDeliver.oName)
	gBefore := effectiveDateString(h.readModelRPC(t, "godo", "account.move", invoiceThenDeliver.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oBefore := effectiveDateString(h.readModelRPC(t, "reference", "account.move", invoiceThenDeliver.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if gBefore != "" || oBefore != "" {
		t.Errorf("invoice-then-deliver: delivery_date before any delivery = godo %q / reference %q, want both unset", gBefore, oBefore)
	}
	deliver(invoiceThenDeliver)
	assertInvoiceMatchesEffective("invoice-then-deliver", invoiceThenDeliver)

	// --- Case 3: an order with no delivery stays unset on its invoice ---
	noDelivery := newOrder()
	h.runPickingMethod(t, "sale.order", "action_confirm", noDelivery.gOrder, noDelivery.oOrder)
	noDelivery.gInvoice = h.invoiceSaleOrderRPC(t, "godo", noDelivery.gOrder, noDelivery.gName)
	noDelivery.oInvoice = h.invoiceSaleOrderRPC(t, "reference", noDelivery.oOrder, noDelivery.oName)
	gNone := effectiveDateString(h.readModelRPC(t, "godo", "account.move", noDelivery.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oNone := effectiveDateString(h.readModelRPC(t, "reference", "account.move", noDelivery.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if gNone != "" {
		t.Errorf("godo invoice from an order with no delivery carries delivery_date %q, want unset", gNone)
	}
	if oNone != "" {
		t.Errorf("reference invoice from an order with no delivery carries delivery_date %q, want unset", oNone)
	}
	t.Logf("equivalent: an order with no delivery invoices with delivery_date unset on both systems")

	// --- Case 4: invoice, POST it, then deliver (a posted invoice) ---
	// APP-ACC-001n settles whether a POSTED invoice's delivery_date follows a
	// later effective_date. The reference's sale_stock override carries no state
	// condition, so any guard has to come from account.move.write's posted-move
	// protection rather than from the compute; it was measured, not assumed. The
	// invoice is created and posted while the order has no delivery (so its
	// delivery_date starts unset), then the delivery is validated so the order's
	// effective_date becomes set. The reference leaves the posted invoice's
	// delivery_date unchanged, so godo's recompute updates draft moves only.
	postedInvoice := newOrder()
	confirmOrder(postedInvoice)
	postedInvoice.gInvoice = h.invoiceSaleOrderRPC(t, "godo", postedInvoice.gOrder, postedInvoice.gName)
	postedInvoice.oInvoice = h.invoiceSaleOrderRPC(t, "reference", postedInvoice.oOrder, postedInvoice.oName)
	gUnposted := effectiveDateString(h.readModelRPC(t, "godo", "account.move", postedInvoice.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oUnposted := effectiveDateString(h.readModelRPC(t, "reference", "account.move", postedInvoice.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if gUnposted != "" || oUnposted != "" {
		t.Errorf("posted-then-deliver: delivery_date before posting = godo %q / reference %q, want both unset", gUnposted, oUnposted)
	}
	h.godoExecuteKWRequired(t, "account.move", "action_post", postedInvoice.gInvoice)
	h.odooExecuteKWRequired(t, "account.move", "action_post", postedInvoice.oInvoice)
	gState, _ := h.readModelRPC(t, "godo", "account.move", postedInvoice.gInvoice, []interface{}{"state"})["state"].(string)
	oState, _ := h.readModelRPC(t, "reference", "account.move", postedInvoice.oInvoice, []interface{}{"state"})["state"].(string)
	if gState != "posted" || oState != "posted" {
		t.Fatalf("posted-then-deliver: invoice state = godo %q / reference %q, want both posted", gState, oState)
	}
	deliver(postedInvoice)
	if gEffective, oEffective := effectiveDateString(h.godoRecordField(t, "sale.order", postedInvoice.gOrder, "effective_date")),
		effectiveDateString(h.odooRecordField(t, "sale.order", postedInvoice.oOrder, "effective_date")); gEffective == "" || oEffective == "" {
		t.Fatalf("posted-then-deliver: effective_date unset after delivery (godo %q reference %q)", gEffective, oEffective)
	}
	gPosted := effectiveDateString(h.readModelRPC(t, "godo", "account.move", postedInvoice.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oPosted := effectiveDateString(h.readModelRPC(t, "reference", "account.move", postedInvoice.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if oPosted != "" {
		t.Errorf("posted-then-deliver: reference posted invoice %d delivery_date = %q after the delivery, want unchanged (unset)", postedInvoice.oInvoice, oPosted)
	}
	if gPosted != oPosted {
		t.Errorf("posted-then-deliver: delivery_date diverges across systems on the posted path: godo %q reference %q", gPosted, oPosted)
	}
	t.Logf("equivalent: a posted invoice's delivery_date does not follow a later effective_date (godo %q / reference %q)", gPosted, oPosted)
}

// deleteSeededAccountMoveDeliveryDate removes fixture rows this differential
// leaves when interrupted: invoices and order lines before their orders and
// partners, and archived products by their name marker, on both sides.
func (h *diffHarness) deleteSeededAccountMoveDeliveryDate(t *testing.T) {
	t.Helper()
	partnerDomain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-DeliveryDate-Customer-"}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read", []interface{}{partnerDomain, []interface{}{"id"}}))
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
		productDomain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-DeliveryDate-Product-"}}
		products := asRecordList(t, side+" product.product search_read",
			h.callModelRPC(t, side, "product.product", "search_read", []interface{}{productDomain, []interface{}{"id"}}))
		for _, product := range products {
			if side == "godo" {
				h.godoArchiveModel(t, "product.product", asInt64(product["id"]))
			} else {
				h.odooArchiveModel(t, "product.product", asInt64(product["id"]))
			}
		}
	}
}
