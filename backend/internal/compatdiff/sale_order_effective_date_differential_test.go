package compatdiff

import (
	"fmt"
	"sort"
	"testing"
	"time"
)

// TestSaleOrderEffectiveDateDifferential pins APP-ACC-001l: sale.order.
// effective_date is the completion date of the order's FIRST completed customer
// delivery, the value account.move.delivery_date will eventually derive from.
//
// sale_stock/models/sale_order.py declares it Datetime("Effective Date",
// compute='_compute_effective_date', store=True, help='Completion date of the
// first delivery order.'); _compute_effective_date filters self.picking_ids to
// state == 'done' and location_dest_id.usage == 'customer', maps date_done and
// assigns min(dates_list, default=False), so a later delivery must leave the
// earliest date in place and an order with no completed delivery stays unset.
// godo has no stored computes, so completePicking maintains the column.
//
// The test compares fields_get of sale.order.effective_date on both sides
// (type, label, store), then asserts the no-delivery case is unset on both, then
// creates an order, runs each system's own sale.order.action_confirm delivery
// flow, validates the transfer and compares the resulting effective_date with
// the delivery's date_done. It then completes a second, later transfer for the
// same order and asserts the value is unchanged, which is the min-over-all-
// completed-deliveries rule rather than a stamp of the transfer just finished.
//
// APP-ACC-001s extends the file to sale.order.picking_ids and delivery_count.
// The reference declares picking_ids as a plain STORED one2many whose inverse
// is the already-built stock.picking.sale_id, and delivery_count as a
// non-stored integer compute whose body is len(self.picking_ids). The test
// compares both fields_get surfaces, then measures the count rule on the pinned
// reference by cancelling one of the order's own transfers and re-reading the
// count: delivery_count does not move and the cancelled transfer stays inside
// picking_ids. godo's inverted one2many is unstored like sale.order.order_line,
// so the reference's store=true on picking_ids is the one metadata flag that
// cannot be reproduced; it is recorded as a divergence, not asserted away.
//
// account.move.delivery_date, returns and the backorder wizard are deliberately
// NOT implemented in this item and stay recorded as open.
func TestSaleOrderEffectiveDateDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "stock.picking") || !h.godoHasModel(t, "sale.order") {
		t.Skip("godo does not expose stock.picking/sale.order; skipping effective_date differential")
	}
	if !h.odooModelInstalled("stock.picking") || !h.odooModelInstalled("sale.order") {
		t.Skip("pinned reference does not install stock.picking/sale.order; skipping effective_date differential")
	}

	// --- fields_get: the stored surface of the compute ---
	const (
		wantType  = "datetime"
		wantLabel = "Effective Date"
	)
	gFields := h.bankStatementFieldSurface(t, "godo", "sale.order")
	oFields := h.bankStatementFieldSurface(t, "reference", "sale.order")
	gField, gOK := gFields["effective_date"]
	oField, oOK := oFields["effective_date"]
	if !gOK {
		t.Fatalf("godo sale.order does not declare effective_date")
	}
	if !oOK {
		t.Fatalf("reference sale.order does not declare effective_date")
	}
	if oType := bankStatementFieldType(oField); oType != wantType {
		t.Errorf("reference sale.order.effective_date type = %q, want %q (the probe's fixed surface moved)", oType, wantType)
	}
	if gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField); gType != oType {
		t.Errorf("sale.order.effective_date type diverges: godo %q != reference %q", gType, oType)
	}
	if gLabel, oLabel := bankStatementFieldString(gField), bankStatementFieldString(oField); gLabel != oLabel || gLabel != wantLabel {
		t.Errorf("sale.order.effective_date label diverges: godo %q reference %q want %q", gLabel, oLabel, wantLabel)
	}
	if gStore, oStore := incotermWiringFieldStore(gField), incotermWiringFieldStore(oField); gStore != oStore || !gStore {
		t.Errorf("sale.order.effective_date store diverges: godo %v reference %v want true", gStore, oStore)
	}
	h.logBankStatementFieldDifference(t, "sale.order", gFields, oFields)

	// --- APP-ACC-001s: the picking_ids / delivery_count surface ---
	gPickField, gPickOK := gFields["picking_ids"]
	oPickField, oPickOK := oFields["picking_ids"]
	if !gPickOK || !oPickOK {
		t.Fatalf("sale.order.picking_ids fields_get: godo present=%v reference present=%v, want present on both", gPickOK, oPickOK)
	}
	for _, tc := range []struct {
		side  string
		field interface{}
	}{{"godo", gPickField}, {"reference", oPickField}} {
		if got := bankStatementFieldType(tc.field); got != "one2many" {
			t.Errorf("%s sale.order.picking_ids type = %q, want one2many", tc.side, got)
		}
		if got := incotermWiringFieldRelation(tc.field); got != "stock.picking" {
			t.Errorf("%s sale.order.picking_ids relation = %q, want stock.picking", tc.side, got)
		}
		if got := bankStatementFieldString(tc.field); got != "Transfers" {
			t.Errorf("%s sale.order.picking_ids label = %q, want Transfers", tc.side, got)
		}
		if got := fieldGetAttributeBool(tc.field, "readonly"); got {
			t.Errorf("%s sale.order.picking_ids readonly = true, want false", tc.side)
		}
		if got := fieldGetAttributeString(tc.field, "relation_field"); got != "sale_id" {
			t.Errorf("%s sale.order.picking_ids relation_field = %q, want sale_id", tc.side, got)
		}
	}
	if oStore := incotermWiringFieldStore(oPickField); !oStore {
		t.Errorf("reference sale.order.picking_ids store = false, want true (the stored-one2many premise moved)")
	} else if gStore := incotermWiringFieldStore(gPickField); gStore {
		t.Errorf("godo sale.order.picking_ids store = true, want false (godo's inverted one2many is unstored like order_line)")
	} else {
		t.Logf("recorded divergence: sale.order.picking_ids store is true in the reference (a plain stored one2many) and false in godo (an inverted one2many), the same shape already recorded for sale.order.order_line")
	}

	gCountField, gCountOK := gFields["delivery_count"]
	oCountField, oCountOK := oFields["delivery_count"]
	if !gCountOK || !oCountOK {
		t.Fatalf("sale.order.delivery_count fields_get: godo present=%v reference present=%v, want present on both", gCountOK, oCountOK)
	}
	for _, tc := range []struct {
		side  string
		field interface{}
	}{{"godo", gCountField}, {"reference", oCountField}} {
		if got := bankStatementFieldType(tc.field); got != "integer" {
			t.Errorf("%s sale.order.delivery_count type = %q, want integer", tc.side, got)
		}
		if got := bankStatementFieldString(tc.field); got != "Delivery Orders" {
			t.Errorf("%s sale.order.delivery_count label = %q, want Delivery Orders", tc.side, got)
		}
		if got := fieldGetAttributeBool(tc.field, "readonly"); !got {
			t.Errorf("%s sale.order.delivery_count readonly = false, want true", tc.side)
		}
		if got := fieldGetAttributeBool(tc.field, "store"); got {
			t.Errorf("%s sale.order.delivery_count store = true, want false", tc.side)
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-EffDate-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-EffDate-Product-%s", seedPrefix, suffix)

	var (
		gPartner, oPartner int64
		gProduct, oProduct int64
		gOrder, oOrder     int64
		gLine, oLine       int64
		gNoOrder, oNoOrder int64
		gOrderName         string
		oOrderName         string
		gPicking, oPicking int64
		gSecond, oSecond   int64
	)
	t.Cleanup(func() {
		// Cancel the orders first (a confirmed order and its open transfer
		// cannot be removed otherwise), then drop the transfers, lines, orders,
		// products and seeds. The reference's action_cancel with
		// disable_cancel_warning takes the direct cancel path, as the other
		// delivery suites do. A transfer already done cannot be unlinked, so it
		// stays in the stock ledger; the test logs that rather than hiding it.
		for _, order := range []int64{gOrder, gNoOrder} {
			if order != 0 {
				h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{order}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}
		for _, order := range []int64{oOrder, oNoOrder} {
			if order != 0 {
				h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{order}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}
		if gOrderName != "" {
			for _, p := range h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", gOrderName}}, []interface{}{"id", "state"}, 10, "id asc") {
				if state, _ := p["state"].(string); state == "done" {
					h.logf("godo done transfer %v left in the stock ledger (a done move cannot be unlinked)", p["id"])
					continue
				}
				h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if oOrderName != "" {
			for _, p := range h.odooSaleDeliveries(t, oOrderName) {
				if state, _ := p["state"].(string); state == "done" {
					h.logf("reference done transfer %v left in the stock ledger (a done move cannot be unlinked)", p["id"])
					continue
				}
				h.odooUnlinkModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}, {"sale.order", gNoOrder}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}, {"sale.order", oNoOrder}} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
		// The products cannot be removed: the completed transfer's moves
		// reference them (and the reference refuses to unlink a done move), so
		// they are archived, the established cleanup for a completed delivery.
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

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})

	// --- no-delivery case: an order nobody delivered stays unset ---
	gNoOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oNoOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	if got := effectiveDateString(h.godoRecordField(t, "sale.order", gNoOrder, "effective_date")); got != "" {
		t.Errorf("godo order %d with no completed delivery has effective_date %q, want unset", gNoOrder, got)
	}
	if got := effectiveDateString(h.odooRecordField(t, "sale.order", oNoOrder, "effective_date")); got != "" {
		t.Errorf("reference order %d with no completed delivery has effective_date %q, want unset", oNoOrder, got)
	}

	// --- delivery case: confirm, validate, compare effective_date ---
	gProduct, _ = h.godoCreateStorableProduct(t, productName)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "is_storable": true})
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
	gOrderName = h.godoOrderName(t, gOrder)
	oOrderName = h.odooOrderName(t, oOrder)

	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	gPickings := h.godoSaleDeliveries(t, gOrderName)
	oPickings := h.odooSaleDeliveries(t, oOrderName)
	if len(gPickings) != 1 || len(oPickings) != 1 {
		t.Fatalf("transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPickings), len(oPickings))
	}
	gPicking, oPicking = asInt64(gPickings[0]["id"]), asInt64(oPickings[0]["id"])
	// Nothing is on hand, so the reference's button_validate would refuse a
	// transfer that reserved nothing; both systems encode the delivered quantity
	// on the move before validating, the way the delivery suites do.
	gMove := h.firstMoveID(t, "godo", gPicking)
	oMove := h.firstMoveID(t, "reference", oPicking)
	h.writeModelRPC(t, "godo", "stock.move", gMove, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oMove, map[string]interface{}{"quantity": 2.0})
	h.runPickingMethod(t, "stock.picking", "button_validate", gPicking, oPicking)
	h.compareReceiptState(t, "sale delivery button_validate", gPicking, oPicking, "done")

	gFirst := effectiveDateString(h.godoRecordField(t, "sale.order", gOrder, "effective_date"))
	oFirst := effectiveDateString(h.odooRecordField(t, "sale.order", oOrder, "effective_date"))
	if gFirst == "" {
		t.Fatalf("godo order %d effective_date unset after its delivery completed, want a value", gOrder)
	}
	if oFirst == "" {
		t.Fatalf("reference order %d effective_date unset after its delivery completed, want a value", oOrder)
	}
	gFirstTime := parseFlexibleTimestamp(t, "godo", gFirst)
	oFirstTime := parseFlexibleTimestamp(t, "reference", oFirst)
	gDone := parseFlexibleTimestamp(t, "godo", fmt.Sprint(h.godoRecordField(t, "stock.picking", gPicking, "date_done")))
	oDone := parseFlexibleTimestamp(t, "reference", fmt.Sprint(h.odooRecordField(t, "stock.picking", oPicking, "date_done")))
	if delta := gFirstTime.Sub(gDone); delta.Abs() > 2*time.Second {
		t.Errorf("godo effective_date %s != its transfer date_done %s (delta %s)", gFirst, gDone.Format("2006-01-02 15:04:05"), delta)
	}
	if delta := oFirstTime.Sub(oDone); delta.Abs() > 2*time.Second {
		t.Errorf("reference effective_date %s != its transfer date_done %s (delta %s)", oFirst, oDone.Format("2006-01-02 15:04:05"), delta)
	}
	if delta := gFirstTime.Sub(oFirstTime); delta.Abs() > 2*time.Minute {
		t.Errorf("effective_date diverges across systems: godo %s reference %s (delta %s)", gFirst, oFirst, delta)
	}
	t.Logf("equivalent: completed delivery -> effective_date (godo %s, reference %s), each equal to its own date_done", gFirst, oFirst)

	// --- APP-ACC-001s: after the first delivery the order lists and counts it ---
	assertSaleOrderPickingLink(t, h, "after first delivery", gOrder, oOrder, []int64{gPicking}, []int64{oPicking})

	// --- second, later delivery: the value stays at the first date ---
	// A transfer completed after the first must not move the value: the
	// reference takes min(date_done) over ALL done customer transfers, so this
	// proves godo re-derives rather than stamps the transfer just completed.
	// The sleep pushes the second completion onto a later second, which the
	// reference's second-resolution date_done needs to make the assertion
	// meaningful.
	time.Sleep(1100 * time.Millisecond)
	// Each side's second transfer must name that side's own records: the ids a
	// godo transfer carries are godo's, not the reference's.
	gCompanyID := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "company_id"))
	gPartnerID := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "partner_id"))
	gTypeID := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "picking_type_id"))
	gSrcID := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "location_id"))
	gDestID := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "location_dest_id"))
	oCompanyID := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "company_id"))
	oPartnerID := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "partner_id"))
	oTypeID := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "picking_type_id"))
	oSrcID := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "location_id"))
	oDestID := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "location_dest_id"))
	// The godo delivery flow leaves company_id null on the transfer (it is
	// resolved from the picking type), so only pass a company that exists.
	gSecondVals := map[string]interface{}{
		"name": gOrderName + "-2", "origin": gOrderName, "sale_id": gOrder, "state": "draft",
		"picking_type_id": gTypeID, "partner_id": gPartnerID,
		"location_id": gSrcID, "location_dest_id": gDestID}
	if gCompanyID != 0 {
		gSecondVals["company_id"] = gCompanyID
	}
	gSecond = h.godoCreateModel(t, "stock.picking", gSecondVals)
	oSecondVals := map[string]interface{}{
		"name": oOrderName + "-2", "origin": oOrderName, "sale_id": oOrder, "state": "draft",
		"picking_type_id": oTypeID, "partner_id": oPartnerID,
		"location_id": oSrcID, "location_dest_id": oDestID}
	if oCompanyID != 0 {
		oSecondVals["company_id"] = oCompanyID
	}
	oSecond = h.odooCreateModel(t, "stock.picking", oSecondVals)
	gMoveVals := map[string]interface{}{
		"name": productName, "product_id": gProduct, "product_uom_qty": 2.0, "quantity": 2.0,
		"location_id": gSrcID, "location_dest_id": gDestID, "picking_id": gSecond, "state": "draft"}
	if gCompanyID != 0 {
		gMoveVals["company_id"] = gCompanyID
	}
	gSecondMove := h.godoCreateModel(t, "stock.move", gMoveVals)
	oMoveVals := map[string]interface{}{
		"name": productName, "product_id": oProduct, "product_uom_qty": 2.0, "quantity": 2.0,
		"location_id": oSrcID, "location_dest_id": oDestID, "picking_id": oSecond}
	if oCompanyID != 0 {
		oMoveVals["company_id"] = oCompanyID
	}
	oSecondMove := h.odooCreateModel(t, "stock.move", oMoveVals)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gSecond, oSecond)
	h.writeModelRPC(t, "godo", "stock.move", gSecondMove, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oSecondMove, map[string]interface{}{"quantity": 2.0})
	h.runPickingMethod(t, "stock.picking", "button_validate", gSecond, oSecond)
	h.compareReceiptState(t, "second delivery button_validate", gSecond, oSecond, "done")

	gAfter := effectiveDateString(h.godoRecordField(t, "sale.order", gOrder, "effective_date"))
	oAfter := effectiveDateString(h.odooRecordField(t, "sale.order", oOrder, "effective_date"))
	if gAfter != gFirst {
		t.Errorf("godo effective_date moved to %s after the second delivery; want the first date %s", gAfter, gFirst)
	}
	if oAfter != oFirst {
		t.Errorf("reference effective_date moved to %s after the second delivery; want the first date %s", oAfter, oFirst)
	}
	// The second date_done really is later, so the assertion above is not
	// vacuous: if it had been stamped with the transfer just completed the
	// value would have changed.
	gSecondDone := parseFlexibleTimestamp(t, "godo", fmt.Sprint(h.godoRecordField(t, "stock.picking", gSecond, "date_done")))
	oSecondDone := parseFlexibleTimestamp(t, "reference", fmt.Sprint(h.odooRecordField(t, "stock.picking", oSecond, "date_done")))
	if !gSecondDone.After(gDone) {
		t.Errorf("godo second transfer date_done %s is not later than the first %s; the min assertion is vacuous", gSecondDone.Format("2006-01-02 15:04:05"), gDone.Format("2006-01-02 15:04:05"))
	}
	if !oSecondDone.After(oDone) {
		t.Errorf("reference second transfer date_done %s is not later than the first %s; the min assertion is vacuous", oSecondDone.Format("2006-01-02 15:04:05"), oDone.Format("2006-01-02 15:04:05"))
	}
	t.Logf("equivalent: a second later delivery (%s / %s) leaves effective_date at the first date (%s / %s)",
		gSecondDone.Format("2006-01-02 15:04:05"), oSecondDone.Format("2006-01-02 15:04:05"), gFirst, oFirst)

	// --- APP-ACC-001s: a second done transfer joins the list and the count ---
	assertSaleOrderPickingLink(t, h, "after second delivery", gOrder, oOrder,
		[]int64{gPicking, gSecond}, []int64{oPicking, oSecond})

	// --- APP-ACC-001s: measure what delivery_count counts ---
	// The reference's _compute_delivery_count is len(self.picking_ids) with no
	// state filter: it is NOT a count of open or done transfers. Measure that on
	// the pinned reference by adding a third transfer, cancelling it, and
	// re-reading both fields, rather than assuming delivery_count tracks only
	// some subset. godo must agree on the same three records.
	gThirdVals := map[string]interface{}{
		"name": gOrderName + "-3", "origin": gOrderName, "sale_id": gOrder, "state": "draft",
		"picking_type_id": gTypeID, "partner_id": gPartnerID,
		"location_id": gSrcID, "location_dest_id": gDestID}
	if gCompanyID != 0 {
		gThirdVals["company_id"] = gCompanyID
	}
	gThird := h.godoCreateModel(t, "stock.picking", gThirdVals)
	oThirdVals := map[string]interface{}{
		"name": oOrderName + "-3", "origin": oOrderName, "sale_id": oOrder, "state": "draft",
		"picking_type_id": oTypeID, "partner_id": oPartnerID,
		"location_id": oSrcID, "location_dest_id": oDestID}
	if oCompanyID != 0 {
		oThirdVals["company_id"] = oCompanyID
	}
	oThird := h.odooCreateModel(t, "stock.picking", oThirdVals)
	h.godoCreateModel(t, "stock.move", map[string]interface{}{
		"name": productName, "product_id": gProduct, "product_uom_qty": 2.0, "quantity": 2.0,
		"location_id": gSrcID, "location_dest_id": gDestID, "picking_id": gThird, "state": "draft"})
	h.odooCreateModel(t, "stock.move", map[string]interface{}{
		"name": productName, "product_id": oProduct, "product_uom_qty": 2.0,
		"location_id": oSrcID, "location_dest_id": oDestID, "picking_id": oThird})
	assertSaleOrderPickingLink(t, h, "third transfer open", gOrder, oOrder,
		[]int64{gPicking, gSecond, gThird}, []int64{oPicking, oSecond, oThird})
	h.runPickingMethod(t, "stock.picking", "action_cancel", gThird, oThird)
	h.compareReceiptState(t, "third transfer action_cancel", gThird, oThird, "cancel")
	// The cancelled transfer is still linked to the order on both sides, and the
	// count still includes it: the reference counts every transfer, not a
	// filtered subset.
	assertSaleOrderPickingLink(t, h, "third transfer cancelled", gOrder, oOrder,
		[]int64{gPicking, gSecond, gThird}, []int64{oPicking, oSecond, oThird})
	t.Logf("equivalent: a cancelled transfer stays in picking_ids and still counts (godo delivery_count=%d, reference delivery_count=%d)",
		asInt64(h.godoRecordField(t, "sale.order", gOrder, "delivery_count")),
		asInt64(h.odooRecordField(t, "sale.order", oOrder, "delivery_count")))
}

// saleOrderPickingIDs normalises a picking_ids read into a sorted id list. The
// reference reads the one2many as bare ids, while godo's REST reader inlines
// each related record (or an [id, display_name] pair in other paths); all three
// shapes are unwrapped to the id.
func saleOrderPickingIDs(value interface{}) []int64 {
	list, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		switch typed := item.(type) {
		case map[string]interface{}:
			ids = append(ids, asInt64(typed["id"]))
		case []interface{}:
			if len(typed) > 0 {
				ids = append(ids, asInt64(typed[0]))
			}
		default:
			ids = append(ids, asInt64(item))
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// fieldGetAttributeBool reads a boolean attribute out of a fields_get entry.
func fieldGetAttributeBool(field interface{}, attribute string) bool {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return false
	}
	value, _ := entry[attribute].(bool)
	return value
}

// fieldGetAttributeString reads a string attribute out of a fields_get entry.
func fieldGetAttributeString(field interface{}, attribute string) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry[attribute].(string)
	return value
}

// assertSaleOrderPickingLink asserts that both orders list exactly the given
// transfers in picking_ids and that delivery_count equals that list's length.
// The reference computes delivery_count as len(self.picking_ids), so a
// cancelled transfer stays counted; the measured count rule is asserted here so
// a divergence on either side is reported rather than assumed away.
func assertSaleOrderPickingLink(t *testing.T, h *diffHarness, label string, gOrder, oOrder int64, wantGodo, wantReference []int64) {
	t.Helper()
	gPicks := saleOrderPickingIDs(h.godoRecordField(t, "sale.order", gOrder, "picking_ids"))
	oPicks := saleOrderPickingIDs(h.odooRecordField(t, "sale.order", oOrder, "picking_ids"))
	if !equalInt64Set(gPicks, wantGodo) {
		t.Errorf("%s: godo sale.order %d picking_ids = %v, want %v", label, gOrder, gPicks, wantGodo)
	}
	if !equalInt64Set(oPicks, wantReference) {
		t.Errorf("%s: reference sale.order %d picking_ids = %v, want %v", label, oOrder, oPicks, wantReference)
	}
	gCount := asInt64(h.godoRecordField(t, "sale.order", gOrder, "delivery_count"))
	oCount := asInt64(h.odooRecordField(t, "sale.order", oOrder, "delivery_count"))
	if gCount != int64(len(wantGodo)) {
		t.Errorf("%s: godo sale.order %d delivery_count = %d, want %d (len of picking_ids)", label, gOrder, gCount, len(wantGodo))
	}
	if oCount != int64(len(wantReference)) {
		t.Errorf("%s: reference sale.order %d delivery_count = %d, want %d (len of picking_ids)", label, oOrder, oCount, len(wantReference))
	}
}

// effectiveDateString normalises a datetime field's unset sentinel (nil, false
// or the empty string) to "" and otherwise returns its string form.
func effectiveDateString(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case bool:
		return ""
	case string:
		return typed
	default:
		return fmt.Sprint(typed)
	}
}

// parseFlexibleTimestamp parses a datetime returned by godo (REST hands out RFC
// 3339) or by the reference (a zone-less "2006-01-02 15:04:05").
func parseFlexibleTimestamp(t *testing.T, side, value string) time.Time {
	t.Helper()
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05.999999"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC()
		}
	}
	t.Fatalf("%s timestamp %q is not a recognised datetime", side, value)
	return time.Time{}
}
