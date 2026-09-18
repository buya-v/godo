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
// APP-ACC-001r adds the show_delivery_date comparison and the
// _inverse_delivery_date write-back comparison. show_delivery_date is the
// reference's non-stored boolean `delivery_date and is_sale_document()`, so it
// is true only for a sale document (out_invoice/out_refund) carrying a
// delivery_date, NOT for every move with a delivery_date. The test creates a
// draft move of each move type on both systems, writes delivery_date directly
// and reads both delivery_date and show_delivery_date back, then repeats the
// direct write on a POSTED move and on a draft invoice linked to a sale order
// whose delivery follows, so the inverse's persistence is measured rather than
// assumed. A side that diverges is recorded, not asserted away.
//
// sale.order.picking_ids as a computed one2many, returns and the backorder
// wizard are deliberately NOT implemented in this item and stay recorded as
// open.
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
	// directMove is a move the APP-ACC-001r cases create directly (not through a
	// sale order) so it can be deleted by id even if the partner sweep misses it.
	type directMove struct {
		side string
		id   int64
	}
	var (
		gPartner, oPartner int64
		gProduct, oProduct int64
		gSeededAccount     int64
		gSeededJournal     int64
		gSeededReceivable  int64
		orders             []*orderPair
		directMoves        []directMove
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
		for _, move := range directMoves {
			// resetAndDeleteSubtotalMove returns a posted move to draft first,
			// which the direct APP-ACC-001r moves need.
			h.resetAndDeleteSubtotalMove(t, move.side, move.id)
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
	gSaleJournal := h.godoSaleJournalOrCreate(t, suffix, gAccount, &gSeededJournal)
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"internal_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gSeededReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZR" + suffix[len(suffix)-6:], "name": seedPrefix + " Delivery Date Receivable " + suffix,
			"internal_type": "asset_receivable",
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

	// --- APP-ACC-001r: show_delivery_date per move type, and the
	// _inverse_delivery_date write-back on a draft, a posted and an
	// order-linked move. ---
	//
	// show_delivery_date is the reference's non-stored boolean
	// `delivery_date and is_sale_document()`, so it follows is_sale_document(),
	// not delivery_date alone: an in_invoice or entry carrying a delivery_date
	// still reads false. The move types are measured, not assumed, and a side
	// that diverges is recorded rather than asserted away.
	saleJournal, incomeAccount := h.odooSaleJournalAndIncomeAccount(t)
	purchaseJournal, expenseAccount := h.odooPurchaseJournalAndExpenseAccount(t)
	generalJournal := h.odooGeneralJournal(t)

	// createDirectMove makes one draft move of the given type on one side with
	// a delivery_date-free pair of balanced lines. The reference enforces the
	// journal's type (a vendor bill in a sale journal is a ValidationError), so
	// it gets a matching journal; godo does not, and show_delivery_date does
	// not depend on the journal, so godo reuses its sale journal for every
	// type. The move is tracked for cleanup.
	createDirectMove := func(side, moveType string) int64 {
		journal, account := gSaleJournal, gAccount
		partner := gPartner
		if side == "reference" {
			partner = oPartner
			switch moveType {
			case "out_invoice", "out_refund":
				journal, account = saleJournal, incomeAccount
			case "in_invoice":
				journal, account = purchaseJournal, expenseAccount
			default:
				journal, account = generalJournal, incomeAccount
			}
		}
		values := map[string]interface{}{
			"name":       "/",
			"move_type":  moveType,
			"journal_id": journal,
			"date":       "2026-01-10",
			"line_ids": []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": "ZQ7 " + moveType, "account_id": account, "debit": 10.0}},
				[]interface{}{0, 0, map[string]interface{}{"name": "ZQ7 " + moveType, "account_id": account, "credit": 10.0}},
			},
		}
		if moveType != "entry" {
			values["partner_id"] = partner
		}
		move := h.createModelRPC(t, side, "account.move", values)
		directMoves = append(directMoves, directMove{side: side, id: move})
		return move
	}

	// Case A: one draft move of every reference move type, delivery_date
	// written directly. The write must be read back (the inverse persists it)
	// and show_delivery_date must follow is_sale_document().
	wantShow := map[string]bool{"out_invoice": true, "in_invoice": false, "out_refund": true, "entry": false}
	for _, moveType := range []string{"out_invoice", "in_invoice", "out_refund", "entry"} {
		gMove := createDirectMove("godo", moveType)
		oMove := createDirectMove("reference", moveType)
		h.writeModelRPC(t, "godo", "account.move", gMove, map[string]interface{}{"delivery_date": "2026-01-15"})
		h.writeModelRPC(t, "reference", "account.move", oMove, map[string]interface{}{"delivery_date": "2026-01-15"})
		gRead := h.readModelRPC(t, "godo", "account.move", gMove, []interface{}{"delivery_date", "show_delivery_date"})
		oRead := h.readModelRPC(t, "reference", "account.move", oMove, []interface{}{"delivery_date", "show_delivery_date"})
		if got := effectiveDateString(gRead["delivery_date"]); got != "2026-01-15" {
			t.Errorf("inverse write-back: godo draft %s delivery_date = %q after an explicit write, want 2026-01-15", moveType, got)
		}
		if got := effectiveDateString(oRead["delivery_date"]); got != "2026-01-15" {
			t.Errorf("inverse write-back: reference draft %s delivery_date = %q after an explicit write, want 2026-01-15", moveType, got)
		}
		gShow, oShow := truthy(gRead["show_delivery_date"]), truthy(oRead["show_delivery_date"])
		if gShow != wantShow[moveType] {
			t.Errorf("godo show_delivery_date on %s = %v, want %v (delivery_date set; is_sale_document gate)", moveType, gShow, wantShow[moveType])
		}
		if oShow != wantShow[moveType] {
			t.Errorf("reference show_delivery_date on %s = %v, want %v; the measured gate changed, re-measure before asserting", moveType, oShow, wantShow[moveType])
		}
		if gShow != oShow {
			t.Errorf("show_delivery_date diverges on %s: godo %v, reference %v", moveType, gShow, oShow)
		}
		t.Logf("show_delivery_date on a draft %s with delivery_date 2026-01-15: godo %v / reference %v", moveType, gShow, oShow)
	}

	// Case B: the inverse on a POSTED move. APP-ACC-001n proved the compute
	// leaves a posted move's delivery_date alone; the direct write must still be
	// possible on a posted move, exactly as measured on the reference.
	gPostedManual := createDirectMove("godo", "out_invoice")
	oPostedManual := createDirectMove("reference", "out_invoice")
	h.writeModelRPC(t, "godo", "account.move", gPostedManual, map[string]interface{}{"delivery_date": "2026-02-02"})
	h.writeModelRPC(t, "reference", "account.move", oPostedManual, map[string]interface{}{"delivery_date": "2026-02-02"})
	h.godoExecuteKWRequired(t, "account.move", "action_post", gPostedManual)
	h.odooExecuteKWRequired(t, "account.move", "action_post", oPostedManual)
	h.writeModelRPC(t, "godo", "account.move", gPostedManual, map[string]interface{}{"delivery_date": "2026-03-03"})
	h.writeModelRPC(t, "reference", "account.move", oPostedManual, map[string]interface{}{"delivery_date": "2026-03-03"})
	gPostedRead := h.readModelRPC(t, "godo", "account.move", gPostedManual, []interface{}{"delivery_date", "show_delivery_date", "state"})
	oPostedRead := h.readModelRPC(t, "reference", "account.move", oPostedManual, []interface{}{"delivery_date", "show_delivery_date", "state"})
	if state, _ := gPostedRead["state"].(string); state != "posted" {
		t.Fatalf("APP-ACC-001r direct godo move state = %q, want posted", state)
	}
	if state, _ := oPostedRead["state"].(string); state != "posted" {
		t.Fatalf("APP-ACC-001r direct reference move state = %q, want posted", state)
	}
	if got := effectiveDateString(gPostedRead["delivery_date"]); got != "2026-03-03" {
		t.Errorf("inverse on a posted move: godo delivery_date = %q after an explicit write, want 2026-03-03", got)
	}
	if got := effectiveDateString(oPostedRead["delivery_date"]); got != "2026-03-03" {
		t.Errorf("inverse on a posted move: reference delivery_date = %q after an explicit write, want 2026-03-03", got)
	}
	t.Logf("the inverse writes delivery_date on a posted out_invoice: godo %q / reference %q (show_delivery_date godo %v / reference %v)",
		effectiveDateString(gPostedRead["delivery_date"]), effectiveDateString(oPostedRead["delivery_date"]),
		truthy(gPostedRead["show_delivery_date"]), truthy(oPostedRead["show_delivery_date"]))

	// Case C: an explicit delivery_date on a draft invoice linked to a sale
	// order, then the delivery that changes the order's effective_date. The
	// inverse must persist the manual value without touching the order, and the
	// later dependency change must recompute it from effective_date on both
	// systems: the reference's inverse is a no-op and does not freeze the value
	// against a genuine dependency change.
	manualOrder := newOrder()
	confirmOrder(manualOrder)
	manualOrder.gInvoice = h.invoiceSaleOrderRPC(t, "godo", manualOrder.gOrder, manualOrder.gName)
	manualOrder.oInvoice = h.invoiceSaleOrderRPC(t, "reference", manualOrder.oOrder, manualOrder.oName)
	gManualBefore := effectiveDateString(h.readModelRPC(t, "godo", "account.move", manualOrder.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oManualBefore := effectiveDateString(h.readModelRPC(t, "reference", "account.move", manualOrder.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if gManualBefore != "" || oManualBefore != "" {
		t.Fatalf("APP-ACC-001r linked invoice before any delivery has delivery_date godo %q / reference %q, want both unset", gManualBefore, oManualBefore)
	}
	h.writeModelRPC(t, "godo", "account.move", manualOrder.gInvoice, map[string]interface{}{"delivery_date": "2025-12-31"})
	h.writeModelRPC(t, "reference", "account.move", manualOrder.oInvoice, map[string]interface{}{"delivery_date": "2025-12-31"})
	gManualRead := effectiveDateString(h.readModelRPC(t, "godo", "account.move", manualOrder.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oManualRead := effectiveDateString(h.readModelRPC(t, "reference", "account.move", manualOrder.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	if gManualRead != "2025-12-31" {
		t.Errorf("inverse write-back on an order-linked draft: godo delivery_date = %q, want 2025-12-31", gManualRead)
	}
	if oManualRead != "2025-12-31" {
		t.Errorf("inverse write-back on an order-linked draft: reference delivery_date = %q, want 2025-12-31", oManualRead)
	}
	gOrderBefore := effectiveDateString(h.readModelRPC(t, "godo", "sale.order", manualOrder.gOrder, []interface{}{"effective_date"})["effective_date"])
	oOrderBefore := effectiveDateString(h.readModelRPC(t, "reference", "sale.order", manualOrder.oOrder, []interface{}{"effective_date"})["effective_date"])
	if gOrderBefore != "" || oOrderBefore != "" {
		t.Errorf("the delivery_date inverse must not write the order's effective_date: godo %q / reference %q, want both unset", gOrderBefore, oOrderBefore)
	}
	deliver(manualOrder)
	gOrderAfter := effectiveDateString(h.readModelRPC(t, "godo", "sale.order", manualOrder.gOrder, []interface{}{"effective_date"})["effective_date"])
	oOrderAfter := effectiveDateString(h.readModelRPC(t, "reference", "sale.order", manualOrder.oOrder, []interface{}{"effective_date"})["effective_date"])
	gAfter := effectiveDateString(h.readModelRPC(t, "godo", "account.move", manualOrder.gInvoice, []interface{}{"delivery_date"})["delivery_date"])
	oAfter := effectiveDateString(h.readModelRPC(t, "reference", "account.move", manualOrder.oInvoice, []interface{}{"delivery_date"})["delivery_date"])
	t.Logf("a manual delivery_date is overwritten once its dependency changes: godo invoice %q vs order %q, reference invoice %q vs order %q", gAfter, gOrderAfter, oAfter, oOrderAfter)
	if gOrderAfter == "" || oOrderAfter == "" {
		t.Fatalf("APP-ACC-001r effective_date unset after delivery (godo %q / reference %q)", gOrderAfter, oOrderAfter)
	}
	if want := parseFlexibleTimestamp(t, "godo", gOrderAfter).Format("2006-01-02"); gAfter != want {
		t.Errorf("godo invoice delivery_date after the dependency change = %q, want the effective_date date part %q", gAfter, want)
	}
	if want := parseFlexibleTimestamp(t, "reference", oOrderAfter).Format("2006-01-02"); oAfter != want {
		t.Errorf("reference invoice delivery_date after the dependency change = %q, want the effective_date date part %q", oAfter, want)
	}
	if gAfter != oAfter {
		t.Errorf("delivery_date after a post-invoice delivery diverges: godo %q / reference %q", gAfter, oAfter)
	}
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

// odooPurchaseJournalAndExpenseAccount resolves the reference's purchase
// journal and an expense account, so a vendor bill can be created directly on
// the reference (which enforces the journal's type). It reads the pinned
// reference only and never changes it.
func (h *diffHarness) odooPurchaseJournalAndExpenseAccount(t *testing.T) (int64, int64) {
	t.Helper()
	var journals []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.journal", "search_read",
		[]interface{}{
			[]interface{}{[]interface{}{"type", "=", "purchase"}},
			[]interface{}{"id"},
		},
		map[string]interface{}{"limit": 1, "order": "id asc"}, &journals); err != nil {
		t.Fatalf("reference search_read purchase account.journal: %v", err)
	}
	if len(journals) == 0 {
		t.Fatalf("reference has no purchase journal")
	}
	var accounts []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.account", "search_read",
		[]interface{}{
			[]interface{}{[]interface{}{"account_type", "=", "expense"}},
			[]interface{}{"id"},
		},
		map[string]interface{}{"limit": 1, "order": "id asc"}, &accounts); err != nil {
		t.Fatalf("reference search_read expense account.account: %v", err)
	}
	if len(accounts) == 0 {
		t.Fatalf("reference has no expense account")
	}
	return asInt64(journals[0]["id"]), asInt64(accounts[0]["id"])
}

// odooGeneralJournal resolves the reference's general journal, so a plain
// journal entry can be created directly on the reference. It reads the pinned
// reference only and never changes it.
func (h *diffHarness) odooGeneralJournal(t *testing.T) int64 {
	t.Helper()
	var journals []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.journal", "search_read",
		[]interface{}{
			[]interface{}{[]interface{}{"type", "=", "general"}},
			[]interface{}{"id"},
		},
		map[string]interface{}{"limit": 1, "order": "id asc"}, &journals); err != nil {
		t.Fatalf("reference search_read general account.journal: %v", err)
	}
	if len(journals) == 0 {
		t.Fatalf("reference has no general journal")
	}
	return asInt64(journals[0]["id"])
}
