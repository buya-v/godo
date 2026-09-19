package compatdiff

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"
)

// TestSaleDeliveryDifferential covers the APP-SALE-001 acceptance scenario's
// quotation -> order -> delivery step. In the pinned reference (sale_stock),
// confirming an order for a storable product launches an outgoing transfer
// whose origin is the order name, with one move per line; cancelling the order
// cancels that transfer. godo's sale.order action_confirm created no transfer
// at all, and its action_cancel only wrote the order state.
//
// Both systems confirm an order of 2 units of a product with nothing on hand,
// so the delivery reads confirmed (nothing to reserve) on both. Both systems
// number the transfer from the outgoing operation type's sequence
// (WH/OUT/NNNNN), which is asserted by form; the counters are independent.
func TestSaleDeliveryDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping sale delivery differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales and stock modules installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "stock.picking", "fields_get",
		[]interface{}{[]interface{}{"origin"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no stock.picking model (%v)", refDB, err)
	}
	if !h.godoHasModel(t, "stock.picking") || !h.godoHasModel(t, "sale.order") {
		t.Skipf("godo at %s does not expose sale.order and stock.picking; skipping sale delivery differential", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-SaleDelivery-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-SaleDelivery-Product-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, gOrder, gLine int64
		oPartner, oProduct, oOrder, oLine int64
		gOrderName, oOrderName            string
		// A second order carries the delivery/return/qty_delivered legs; the
		// first order keeps the existing cancellation coverage.
		gOrder2, gLine2, gWizard2          int64
		oOrder2, oLine2, oWizard2          int64
		gOrderName2, oOrderName2           string
		gDeliveryOutName, oDeliveryOutName string
		gReturn2, oReturn2                 int64
		// A third order carries the partial-delivery/backorder leg: a demand of
		// 5 against the 2 units put on hand, so the delivery reserves only 2 and
		// qty_delivered must read 2 after the backorder wizard completes the
		// reserved part and 5 after the backorder itself is delivered.
		gOrder3, gLine3, gWizard3 int64
		oOrder3, oLine3, oWizard3 int64
		gOrderName3, oOrderName3  string
		gReceipt3, oReceipt3      int64
		gPicking3, oPicking3      int64
		gBackorder3, oBackorder3  int64
		receipt3Done              bool
		// A to_refund-false return against the third order's backorder: the
		// wizard line defaults true but can be cleared, and a return move with
		// to_refund false does not lower the delivered quantity.
		gWizard3b, oWizard3b int64
		gReturn3, oReturn3   int64
	)
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// Cancel first (a confirmed order and its reserved transfer cannot be
		// removed otherwise), then drop the transfers, the order and the seeds.
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if gOrderName != "" {
			for _, p := range h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", gOrderName}}, []interface{}{"id"}, 10, "id asc") {
				h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if oOrderName != "" {
			for _, p := range h.odooSaleDeliveries(t, oOrderName) {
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
		// The second order's delivery and return end up done, so they cannot be
		// unlinked (their documents would have to be opened and cancelled in the
		// UI). Everything that is still removable is removed: the wizards, the
		// order lines and the orders.
		if gOrder2 != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder2}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if oOrder2 != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder2}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if gOrderName2 != "" {
			for _, p := range h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", gOrderName2}}, []interface{}{"id"}, 10, "id asc") {
				h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if oOrderName2 != "" {
			for _, p := range h.odooSaleDeliveries(t, oOrderName2) {
				h.odooUnlinkModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if gWizard2 != 0 {
			h.godoDeleteModel(t, "stock.return.picking", gWizard2)
		}
		// The reference wizard is a TransientModel whose ACL denies unlink; it
		// is left to Odoo's autovacuum, as TestStockReturnDifferential does.
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine2}, {"sale.order", gOrder2}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine2}, {"sale.order", oOrder2}} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
		// The third order's delivery and its backorder end up done, so they
		// cannot be unlinked; they stay behind prefixed ZQ7. Cancel the order to
		// drop any still-open transfer, then remove the wizard, the order line
		// and the order. The receipt of 2 is done as well and stays behind.
		if gOrder3 != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder3}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if oOrder3 != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder3}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		if gOrderName3 != "" {
			for _, p := range h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", gOrderName3}}, []interface{}{"id"}, 10, "id asc") {
				h.godoDeleteModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if oOrderName3 != "" {
			for _, p := range h.odooSaleDeliveries(t, oOrderName3) {
				h.odooUnlinkModel(t, "stock.picking", asInt64(p["id"]))
			}
		}
		if gWizard3 != 0 {
			h.godoDeleteModel(t, "stock.backorder.confirmation", gWizard3)
		}
		if gWizard3b != 0 {
			h.godoDeleteModel(t, "stock.return.picking", gWizard3b)
		}
		if !receipt3Done {
			if gReceipt3 != 0 {
				h.godoDeleteModel(t, "stock.picking", gReceipt3)
			}
			if oReceipt3 != 0 {
				h.odooUnlinkModel(t, "stock.picking", oReceipt3)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine3}, {"sale.order", gOrder3}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine3}, {"sale.order", oOrder3}} {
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

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct, _ = h.godoCreateStorableProduct(t, productName)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "is_storable": true})

	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	lineValues := func(order, product int64) map[string]interface{} {
		return map[string]interface{}{"order_id": order, "product_id": product, "product_uom_qty": 2.0, "price_unit": 10.0}
	}
	gLine = h.godoCreateModel(t, "sale.order.line", lineValues(gOrder, gProduct))
	oLine = h.odooCreateModel(t, "sale.order.line", lineValues(oOrder, oProduct))
	gOrderName = h.godoOrderName(t, gOrder)
	oOrderName = h.odooOrderName(t, oOrder)

	// A transfer created without a name takes the next number of its operation
	// type's sequence on both systems (the reference's computed name; godo's
	// create default). Both are drafts and are removed straight away.
	gType := h.godoPickingType(t, "outgoing")
	oType := h.odooPickingType(t, "outgoing")
	gSrc, gDst := h.godoLocationByUsage(t, "internal"), h.godoLocationByUsage(t, "customer")
	gUnnamed := h.godoCreateModel(t, "stock.picking", map[string]interface{}{
		"picking_type_id": m2oIDOrZero(gType["id"]), "location_id": gSrc, "location_dest_id": gDst,
	})
	oUnnamed := h.odooCreateModel(t, "stock.picking", map[string]interface{}{
		"picking_type_id":  m2oIDOrZero(oType["id"]),
		"location_id":      m2oIDOrZero(oType["default_location_src_id"]),
		"location_dest_id": m2oIDOrZero(oType["default_location_dest_id"]),
	})
	gUnnamedName := h.godoRecordField(t, "stock.picking", gUnnamed, "name")
	oUnnamedName := h.odooRecordField(t, "stock.picking", oUnnamed, "name")
	h.godoDeleteModel(t, "stock.picking", gUnnamed)
	h.odooUnlinkModel(t, "stock.picking", oUnnamed)
	for side, name := range map[string]interface{}{"godo": gUnnamedName, "reference": oUnnamedName} {
		if s, _ := name.(string); !outgoingNamePattern.MatchString(s) {
			t.Errorf("%s unnamed transfer name = %v, want the outgoing sequence form WH/OUT/NNNNN", side, name)
		}
	}

	// Before confirmation neither system has a transfer for the order.
	if n := len(h.godoSaleDeliveries(t, gOrderName)); n != 0 {
		t.Fatalf("godo has %d transfers for draft order %s, want 0", n, gOrderName)
	}
	if n := len(h.odooSaleDeliveries(t, oOrderName)); n != 0 {
		t.Fatalf("reference has %d transfers for draft order %s, want 0", n, oOrderName)
	}

	// Step 1: confirming launches exactly one outgoing transfer for the order.
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	gPickings := h.godoSaleDeliveries(t, gOrderName)
	oPickings := h.odooSaleDeliveries(t, oOrderName)
	if len(gPickings) != 1 || len(oPickings) != 1 {
		t.Fatalf("transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPickings), len(oPickings))
	}
	gPicking, oPicking := gPickings[0], oPickings[0]
	gPickingID, oPickingID := asInt64(gPicking["id"]), asInt64(oPicking["id"])
	for side, name := range map[string]interface{}{"godo": gPicking["name"], "reference": oPicking["name"]} {
		if s, _ := name.(string); !outgoingNamePattern.MatchString(s) {
			t.Errorf("%s delivery name = %v, want the outgoing sequence form WH/OUT/NNNNN", side, name)
		}
	}

	if got, want := m2oIDOrZero(gPicking["partner_id"]), gPartner; got != want {
		t.Errorf("godo transfer partner = %d, want the order partner %d", got, want)
	}
	if got, want := m2oIDOrZero(oPicking["partner_id"]), oPartner; got != want {
		t.Errorf("reference transfer partner = %d, want the order partner %d", got, want)
	}
	gCode := h.godoRecordField(t, "stock.picking.type", m2oIDOrZero(gPicking["picking_type_id"]), "code")
	oCode := h.odooRecordField(t, "stock.picking.type", m2oIDOrZero(oPicking["picking_type_id"]), "code")
	if gCode != "outgoing" || oCode != "outgoing" {
		t.Errorf("transfer operation type: godo %v, reference %v, want outgoing on both", gCode, oCode)
	}
	for _, loc := range []struct {
		field, usage string
	}{{"location_id", "internal"}, {"location_dest_id", "customer"}} {
		gUsage := h.godoRecordField(t, "stock.location", m2oIDOrZero(gPicking[loc.field]), "usage")
		oUsage := h.odooRecordField(t, "stock.location", m2oIDOrZero(oPicking[loc.field]), "usage")
		if gUsage != loc.usage || oUsage != loc.usage {
			t.Errorf("transfer %s usage: godo %v, reference %v, want %s on both", loc.field, gUsage, oUsage, loc.usage)
		}
	}
	h.compareReceiptState(t, "sale order action_confirm", gPickingID, oPickingID, "confirmed")
	h.compareMoveStates(t, "sale order action_confirm", gPickingID, oPickingID, []string{"confirmed"})
	gQty := h.godoRecordField(t, "stock.move", h.firstMoveID(t, "godo", gPickingID), "product_uom_qty")
	oQty := h.odooRecordField(t, "stock.move", h.firstMoveID(t, "reference", oPickingID), "product_uom_qty")
	if g, _ := numericFrom(gQty); g != 2 {
		t.Errorf("godo delivery move demand = %v, want 2", gQty)
	}
	if o, _ := numericFrom(oQty); o != 2 {
		t.Errorf("reference delivery move demand = %v, want 2", oQty)
	}

	// Step 1b: the delivery move links back to the sale.order.line it fulfils.
	// The reference's sale_stock stamps sale_line_id when it launches the
	// delivery; godo's stock.move had no such column, so the move carried only
	// the order name in `reference`. The line id is the stored link a reader
	// such as sale.order.line.qty_delivered sums over.
	gMoveID := h.firstMoveID(t, "godo", gPickingID)
	oMoveID := h.firstMoveID(t, "reference", oPickingID)
	gSaleLine := m2oIDOrZero(h.godoRecordField(t, "stock.move", gMoveID, "sale_line_id"))
	oSaleLine := m2oIDOrZero(h.odooRecordField(t, "stock.move", oMoveID, "sale_line_id"))
	if gSaleLine != gLine {
		t.Errorf("godo delivery move %d sale_line_id = %d, want the order line %d", gMoveID, gSaleLine, gLine)
	}
	if oSaleLine != oLine {
		t.Errorf("reference delivery move %d sale_line_id = %d, want the order line %d", oMoveID, oSaleLine, oLine)
	}

	// Step 2: cancelling the order cancels its open transfer. The reference's
	// action_cancel opens the sale.order.cancel wizard for a confirmed order;
	// its confirm button calls action_cancel with disable_cancel_warning, which
	// is what both calls pass here so both take the direct cancel path and the
	// transfers are cancelled. TestSaleLifecycleDifferential pins the wizard
	// path itself.
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("godo sale.order action_cancel: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("reference sale.order action_cancel: %v %+v", err, class)
	}
	h.compareReceiptState(t, "sale order action_cancel", gPickingID, oPickingID, "cancel")
	h.compareMoveStates(t, "sale order action_cancel", gPickingID, oPickingID, []string{"cancel"})

	// Step 3: validate the delivery and read the computed qty_delivered. A second
	// order reuses the same partner and product. The transfer is confirmed but
	// nothing is on hand, so the reference's button_validate would refuse a
	// transfer that reserved nothing; both systems encode the delivered quantity
	// on the move first, which is what the transfer form and the reference's
	// _set_quantity_done do.
	gOrder2 = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder2 = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine2 = h.godoCreateModel(t, "sale.order.line", lineValues(gOrder2, gProduct))
	oLine2 = h.odooCreateModel(t, "sale.order.line", lineValues(oOrder2, oProduct))
	gOrderName2 = h.godoOrderName(t, gOrder2)
	oOrderName2 = h.odooOrderName(t, oOrder2)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder2, oOrder2)

	gPicks2 := h.godoSaleDeliveries(t, gOrderName2)
	oPicks2 := h.odooSaleDeliveries(t, oOrderName2)
	if len(gPicks2) != 1 || len(oPicks2) != 1 {
		t.Fatalf("second order transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPicks2), len(oPicks2))
	}
	gPicking2, oPicking2 := asInt64(gPicks2[0]["id"]), asInt64(oPicks2[0]["id"])

	// Rename the reference's auto-sequenced transfers so the records this suite
	// leaves in the shared reference are identifiable as its seed.
	gDeliveryOutName = productName + "-OUT"
	oDeliveryOutName = productName + "-OUT"
	h.writeModelRPC(t, "godo", "stock.picking", gPicking2, map[string]interface{}{"name": gDeliveryOutName})
	h.writeModelRPC(t, "reference", "stock.picking", oPicking2, map[string]interface{}{"name": oDeliveryOutName})

	gMoveID2 := h.firstMoveID(t, "godo", gPicking2)
	oMoveID2 := h.firstMoveID(t, "reference", oPicking2)
	h.writeModelRPC(t, "godo", "stock.move", gMoveID2, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oMoveID2, map[string]interface{}{"quantity": 2.0})
	h.runPickingMethod(t, "stock.picking", "button_validate", gPicking2, oPicking2)
	h.compareReceiptState(t, "sale delivery button_validate", gPicking2, oPicking2, "done")
	h.compareMoveStates(t, "sale delivery button_validate", gPicking2, oPicking2, []string{"done"})

	gDelivered := h.godoRecordField(t, "sale.order.line", gLine2, "qty_delivered")
	oDelivered := h.odooRecordField(t, "sale.order.line", oLine2, "qty_delivered")
	if g, _ := numericFrom(gDelivered); g != 2 {
		t.Errorf("godo sale.order.line %d qty_delivered = %v, want 2", gLine2, gDelivered)
	}
	if o, _ := numericFrom(oDelivered); o != 2 {
		t.Errorf("reference sale.order.line %d qty_delivered = %v, want 2", oLine2, oDelivered)
	}
	t.Logf("equivalent: sale delivery button_validate -> qty_delivered 2 (godo %v, reference %v)", gDelivered, oDelivered)

	// Step 3b: qty_delivered is stored, so a domain can filter on it. The
	// reference has always stored it; godo used to compute it on read, which let
	// a caller read the value but not search, group or sort by it. Filtering the
	// line's own order on qty_delivered must return it on both systems, and a
	// value the line does not carry must return nothing, so the domain is
	// applied rather than ignored.
	gDeliveredSearch := h.godoSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", gOrder2}, []interface{}{"qty_delivered", "=", 2}})
	oDeliveredSearch := h.odooSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", oOrder2}, []interface{}{"qty_delivered", "=", 2}})
	if len(gDeliveredSearch) != 1 || asInt64(gDeliveredSearch[0]["id"]) != gLine2 {
		t.Errorf("godo search_read sale.order.line qty_delivered = 2 for order %d returned %v, want just line %d", gOrder2, gDeliveredSearch, gLine2)
	}
	if len(oDeliveredSearch) != 1 || asInt64(oDeliveredSearch[0]["id"]) != oLine2 {
		t.Errorf("reference search_read sale.order.line qty_delivered = 2 for order %d returned %v, want just line %d", oOrder2, oDeliveredSearch, oLine2)
	}
	gNoDelivered := h.godoSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", gOrder2}, []interface{}{"qty_delivered", "=", 7}})
	oNoDelivered := h.odooSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", oOrder2}, []interface{}{"qty_delivered", "=", 7}})
	if len(gNoDelivered) != 0 {
		t.Errorf("godo search_read sale.order.line qty_delivered = 7 returned %v, want no rows so the domain is applied", gNoDelivered)
	}
	if len(oNoDelivered) != 0 {
		t.Errorf("reference search_read sale.order.line qty_delivered = 7 returned %v, want no rows so the domain is applied", oNoDelivered)
	}
	t.Logf("equivalent: search_read sale.order.line qty_delivered = 2 finds line %d on both (godo %d rows, reference %d rows)", gLine2, len(gDeliveredSearch), len(oDeliveredSearch))

	// Step 4: return the delivered units. Both wizards default their line to
	// zero quantity, so the 2 units are written before action_create_returns
	// builds and assigns the incoming transfer.
	gWizard2 = h.godoCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": gPicking2})
	oWizard2 = h.odooCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": oPicking2})
	gReturnLines := h.returnWizardLineIDs(t, true, gWizard2)
	oReturnLines := h.returnWizardLineIDs(t, false, oWizard2)
	if len(gReturnLines) != 1 || len(oReturnLines) != 1 {
		t.Fatalf("return wizard lines: godo %d, reference %d, want 1 each", len(gReturnLines), len(oReturnLines))
	}
	// stock_account's StockReturnPickingLine defaults to_refund true, so the
	// wizard offers a refunding return unless the operator clears it.
	if got, ok := h.godoRecordField(t, "stock.return.picking.line", gReturnLines[0], "to_refund").(bool); !ok || !got {
		t.Errorf("godo return wizard line %d to_refund = %v, want the default true", gReturnLines[0], got)
	}
	if got, ok := h.odooRecordField(t, "stock.return.picking.line", oReturnLines[0], "to_refund").(bool); !ok || !got {
		t.Errorf("reference return wizard line %d to_refund = %v, want the default true", oReturnLines[0], got)
	}
	h.writeReturnLineQuantity(t, true, gReturnLines[0], 2.0)
	h.writeReturnLineQuantity(t, false, oReturnLines[0], 2.0)

	gResult2, gClass2, err := h.godoExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{gWizard2}}, nil)
	if err != nil {
		t.Fatalf("godo action_create_returns transport failure: %v", err)
	}
	if gClass2 != nil {
		t.Fatalf("godo action_create_returns failed: %s: %s", gClass2.Name, gClass2.Message)
	}
	gAction2, ok := gResult2.(map[string]interface{})
	if !ok {
		t.Fatalf("godo action_create_returns returned %T (%v), want the return action mapping", gResult2, gResult2)
	}
	gReturn2 = asInt64(gAction2["res_id"])
	oResult2, oClass2, err := h.odooExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{oWizard2}}, nil)
	if err != nil {
		t.Fatalf("reference action_create_returns transport failure: %v", err)
	}
	if oClass2 != nil {
		t.Fatalf("reference action_create_returns failed: %s: %s", oClass2.Name, oClass2.Message)
	}
	oAction2, ok := oResult2.(map[string]interface{})
	if !ok {
		t.Fatalf("reference action_create_returns returned %T (%v), want the return action mapping", oResult2, oResult2)
	}
	oReturn2 = asInt64(oAction2["res_id"])
	if gReturn2 == 0 || oReturn2 == 0 {
		t.Fatalf("action_create_returns res_id: godo %d, reference %d, want the new transfer on both", gReturn2, oReturn2)
	}
	h.compareReturnAction(t, gAction2, oAction2, gReturn2, oReturn2)
	h.writeModelRPC(t, "godo", "stock.picking", gReturn2, map[string]interface{}{"name": gDeliveryOutName + "-RET"})
	h.writeModelRPC(t, "reference", "stock.picking", oReturn2, map[string]interface{}{"name": oDeliveryOutName + "-RET"})
	h.compareReceiptState(t, "sale return action_create_returns", gReturn2, oReturn2, "assigned")
	h.compareMoveStates(t, "sale return action_create_returns", gReturn2, oReturn2, []string{"assigned"})

	// Step 4b: the return move reverses the delivery move and, through the
	// sale_line_id createReturnPicking now copies, still links to the order line.
	gDeliveryMove2, _ := h.singleMoveLink(t, true, gPicking2)
	oDeliveryMove2, _ := h.singleMoveLink(t, false, oPicking2)
	gReturnMove2, gReturned2 := h.singleMoveLink(t, true, gReturn2)
	oReturnMove2, oReturned2 := h.singleMoveLink(t, false, oReturn2)
	if gReturned2 != gDeliveryMove2 {
		t.Errorf("godo return move origin_returned_move_id = %d, want the delivery move %d", gReturned2, gDeliveryMove2)
	}
	if oReturned2 != oDeliveryMove2 {
		t.Errorf("reference return move origin_returned_move_id = %d, want the delivery move %d", oReturned2, oDeliveryMove2)
	}
	if got := m2oIDOrZero(h.godoRecordField(t, "stock.move", gReturnMove2, "sale_line_id")); got != gLine2 {
		t.Errorf("godo return move %d sale_line_id = %d, want the order line %d", gReturnMove2, got, gLine2)
	}
	if got := m2oIDOrZero(h.odooRecordField(t, "stock.move", oReturnMove2, "sale_line_id")); got != oLine2 {
		t.Errorf("reference return move %d sale_line_id = %d, want the order line %d", oReturnMove2, got, oLine2)
	}
	// The default return move carries the wizard line's true to_refund, so it
	// subtracts from qty_delivered when it is done.
	if got, ok := h.godoRecordField(t, "stock.move", gReturnMove2, "to_refund").(bool); !ok || !got {
		t.Errorf("godo return move %d to_refund = %v, want true copied from the wizard line", gReturnMove2, got)
	}
	if got, ok := h.odooRecordField(t, "stock.move", oReturnMove2, "to_refund").(bool); !ok || !got {
		t.Errorf("reference return move %d to_refund = %v, want true copied from the wizard line", oReturnMove2, got)
	}

	// Step 5: validate the return; the done return move subtracts, so the line's
	// qty_delivered drops back to 0 on both systems.
	h.runPickingMethod(t, "stock.picking", "button_validate", gReturn2, oReturn2)
	h.compareReceiptState(t, "sale return button_validate", gReturn2, oReturn2, "done")
	h.compareMoveStates(t, "sale return button_validate", gReturn2, oReturn2, []string{"done"})
	gDeliveredAfter := h.godoRecordField(t, "sale.order.line", gLine2, "qty_delivered")
	oDeliveredAfter := h.odooRecordField(t, "sale.order.line", oLine2, "qty_delivered")
	if g, _ := numericFrom(gDeliveredAfter); g != 0 {
		t.Errorf("godo sale.order.line %d qty_delivered after return = %v, want 0", gLine2, gDeliveredAfter)
	}
	if o, _ := numericFrom(oDeliveredAfter); o != 0 {
		t.Errorf("reference sale.order.line %d qty_delivered after return = %v, want 0", oLine2, oDeliveredAfter)
	}
	t.Logf("equivalent: sale return button_validate -> qty_delivered 0 (godo %v, reference %v)", gDeliveredAfter, oDeliveredAfter)

	// Step 5b: the done return recomputed the stored column, so the filter now
	// finds the line at 0 and no longer at 2 on both systems. This is the
	// recompute-on-return half of APP-SALE-001: the column must track the moves,
	// not just hold the value written when the delivery was validated.
	gZeroSearch := h.godoSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", gOrder2}, []interface{}{"qty_delivered", "=", 0}})
	oZeroSearch := h.odooSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", oOrder2}, []interface{}{"qty_delivered", "=", 0}})
	if len(gZeroSearch) != 1 || asInt64(gZeroSearch[0]["id"]) != gLine2 {
		t.Errorf("godo search_read sale.order.line qty_delivered = 0 after the return returned %v, want just line %d", gZeroSearch, gLine2)
	}
	if len(oZeroSearch) != 1 || asInt64(oZeroSearch[0]["id"]) != oLine2 {
		t.Errorf("reference search_read sale.order.line qty_delivered = 0 after the return returned %v, want just line %d", oZeroSearch, oLine2)
	}
	gStaleSearch := h.godoSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", gOrder2}, []interface{}{"qty_delivered", "=", 2}})
	oStaleSearch := h.odooSearchSaleLines(t, []interface{}{
		[]interface{}{"order_id", "=", oOrder2}, []interface{}{"qty_delivered", "=", 2}})
	if len(gStaleSearch) != 0 {
		t.Errorf("godo search_read sale.order.line qty_delivered = 2 after the return returned %v, want no rows", gStaleSearch)
	}
	if len(oStaleSearch) != 0 {
		t.Errorf("reference search_read sale.order.line qty_delivered = 2 after the return returned %v, want no rows", oStaleSearch)
	}
	t.Logf("equivalent: search_read sale.order.line qty_delivered = 0 after the return finds line %d on both (godo %d rows, reference %d rows)", gLine2, len(gZeroSearch), len(oZeroSearch))

	// Step 6: partial delivery through the backorder wizard. A third order
	// demands 5 while only 2 are on hand, so both systems reserve the 2 and read
	// the delivery partially available with qty_delivered still 0.
	// button_validate returns the backorder wizard action, and the wizard's
	// process choice completes the reserved 2 and leaves a confirmed backorder
	// for the remaining 3. qty_delivered then reads 2. Delivering the backorder
	// drives it to 5 on both systems, which the reference does because its
	// backorder move copies the original move's sale_line_id
	// (_create_backorder); godo's backorder move had dropped that link, so its
	// qty_delivered stayed at 2.
	oInType := h.odooPickingType(t, "incoming")
	oInSrc := m2oIDOrZero(oInType["default_location_src_id"])
	oInDst := m2oIDOrZero(oInType["default_location_dest_id"])
	gInType := h.godoPickingType(t, "incoming")
	gInSrc := m2oIDOrZero(gInType["default_location_src_id"])
	if gInSrc == 0 {
		gInSrc = h.godoLocationByUsage(t, "supplier")
	}
	gInDst := m2oIDOrZero(gInType["default_location_dest_id"])
	if gInDst == 0 {
		gInDst = h.godoLocationByUsage(t, "internal")
	}
	if oInSrc == 0 || oInDst == 0 || gInSrc == 0 || gInDst == 0 {
		t.Fatalf("could not resolve receipt locations: odoo(%d->%d) godo(%d->%d)", oInSrc, oInDst, gInSrc, gInDst)
	}
	receipt3Name := fmt.Sprintf("%s/PARTIAL-IN/%s", seedPrefix, suffix)
	oReceipt3 = h.odooCreatePickingWithMove(t, receipt3Name, m2oIDOrZero(oInType["id"]), oInSrc, oInDst, oProduct, 2.0)
	gReceipt3 = h.godoCreatePickingWithMove(t, receipt3Name, m2oIDOrZero(gInType["id"]), gInSrc, gInDst, gProduct, 2.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gReceipt3, oReceipt3)
	h.runPickingMethod(t, "stock.picking", "button_validate", gReceipt3, oReceipt3)
	receipt3Done = true
	h.compareReceiptState(t, "partial receipt button_validate", gReceipt3, oReceipt3, "done")
	h.compareOnHand(t, "partial receipt button_validate", gProduct, oProduct, 2.0)

	gOrder3 = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder3 = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	fiveLine := func(order, product int64) map[string]interface{} {
		return map[string]interface{}{"order_id": order, "product_id": product, "product_uom_qty": 5.0, "price_unit": 10.0}
	}
	gLine3 = h.godoCreateModel(t, "sale.order.line", fiveLine(gOrder3, gProduct))
	oLine3 = h.odooCreateModel(t, "sale.order.line", fiveLine(oOrder3, oProduct))
	gOrderName3 = h.godoOrderName(t, gOrder3)
	oOrderName3 = h.odooOrderName(t, oOrder3)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder3, oOrder3)

	gPicks3 := h.godoSaleDeliveries(t, gOrderName3)
	oPicks3 := h.odooSaleDeliveries(t, oOrderName3)
	if len(gPicks3) != 1 || len(oPicks3) != 1 {
		t.Fatalf("third order transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPicks3), len(oPicks3))
	}
	gPicking3, oPicking3 = asInt64(gPicks3[0]["id"]), asInt64(oPicks3[0]["id"])
	partialName := fmt.Sprintf("%s/PARTIAL-OUT/%s", seedPrefix, suffix)
	h.writeModelRPC(t, "godo", "stock.picking", gPicking3, map[string]interface{}{"name": partialName})
	h.writeModelRPC(t, "reference", "stock.picking", oPicking3, map[string]interface{}{"name": partialName})

	h.compareReceiptState(t, "partial order action_confirm", gPicking3, oPicking3, "assigned")
	h.compareMoveStates(t, "partial order action_confirm", gPicking3, oPicking3, []string{"partially_available"})
	h.compareReserved(t, "partial order action_confirm", gProduct, oProduct, 2.0)
	h.compareOnHand(t, "partial order action_confirm", gProduct, oProduct, 2.0)
	for side, line := range map[string]int64{"godo": gLine3, "reference": oLine3} {
		var delivered interface{}
		if side == "godo" {
			delivered = h.godoRecordField(t, "sale.order.line", line, "qty_delivered")
		} else {
			delivered = h.odooRecordField(t, "sale.order.line", line, "qty_delivered")
		}
		if v, _ := numericFrom(delivered); v != 0 {
			t.Errorf("%s sale.order.line %d qty_delivered before the partial delivery = %v, want 0", side, line, delivered)
		}
	}

	// button_validate opens the backorder wizard on both systems and leaves the
	// transfer ready with its reservation intact.
	h.compareButtonValidateBackorderAction(t, "partial order button_validate", gPicking3, oPicking3)
	h.compareReceiptState(t, "partial order button_validate", gPicking3, oPicking3, "assigned")
	h.compareMoveStates(t, "partial order button_validate", gPicking3, oPicking3, []string{"partially_available"})
	h.compareReserved(t, "partial order button_validate", gProduct, oProduct, 2.0)

	// The wizard's process choice completes the reserved 2 and leaves a 3-unit
	// backorder holding the rest, with nothing on hand.
	gWizard3 = h.godoCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(gPicking3))
	oWizard3 = h.odooCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(oPicking3))
	h.compareWizardPickIDs(t, "sale partial order process wizard", gWizard3, oWizard3, gPicking3, oPicking3)
	gProcessKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{gPicking3}}}
	oProcessKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{oPicking3}}}
	if _, gClass, err := h.godoExecuteKW(t, "stock.backorder.confirmation", "process", []interface{}{[]interface{}{gWizard3}}, gProcessKwargs); err != nil || gClass != nil {
		t.Fatalf("godo backorder confirmation process failed: %v %+v", err, gClass)
	}
	if _, oClass, err := h.odooExecuteKW(t, "stock.backorder.confirmation", "process", []interface{}{[]interface{}{oWizard3}}, oProcessKwargs); err != nil || oClass != nil {
		t.Fatalf("reference backorder confirmation process failed: %v %+v", err, oClass)
	}
	gBackorder3 = h.godoBackorderOf(t, gPicking3)
	oBackorder3 = h.odooBackorderOf(t, oPicking3)
	// Rename the backorder so the leftover in the shared reference carries the
	// ZQ7 seed prefix rather than the outgoing sequence.
	h.writeModelRPC(t, "godo", "stock.picking", gBackorder3, map[string]interface{}{"name": partialName + "-BACK"})
	h.writeModelRPC(t, "reference", "stock.picking", oBackorder3, map[string]interface{}{"name": partialName + "-BACK"})
	h.compareReceiptState(t, "partial order backorder process", gPicking3, oPicking3, "done")
	h.compareMoveStates(t, "partial order backorder process", gPicking3, oPicking3, []string{"done"})
	h.compareOnHand(t, "partial order backorder process", gProduct, oProduct, 0.0)
	h.compareReserved(t, "partial order backorder process", gProduct, oProduct, 0.0)
	h.compareBackorder(t, gBackorder3, oBackorder3, gPicking3, oPicking3, 3.0)

	gDeliveredPartial := h.godoRecordField(t, "sale.order.line", gLine3, "qty_delivered")
	oDeliveredPartial := h.odooRecordField(t, "sale.order.line", oLine3, "qty_delivered")
	if g, _ := numericFrom(gDeliveredPartial); g != 2 {
		t.Errorf("godo sale.order.line %d qty_delivered after the partial delivery = %v, want 2", gLine3, gDeliveredPartial)
	}
	if o, _ := numericFrom(oDeliveredPartial); o != 2 {
		t.Errorf("reference sale.order.line %d qty_delivered after the partial delivery = %v, want 2", oLine3, oDeliveredPartial)
	}
	t.Logf("equivalent: partial delivery through the backorder wizard -> qty_delivered 2 (godo %v, reference %v)", gDeliveredPartial, oDeliveredPartial)

	// Step 7: the backorder move keeps the order-line link, so delivering it
	// adds to qty_delivered. Nothing is on hand, so both sides take the written
	// quantity as the done amount and complete.
	gBackorderMove := h.firstMoveID(t, "godo", gBackorder3)
	oBackorderMove := h.firstMoveID(t, "reference", oBackorder3)
	if got := m2oIDOrZero(h.godoRecordField(t, "stock.move", gBackorderMove, "sale_line_id")); got != gLine3 {
		t.Errorf("godo backorder move %d sale_line_id = %d, want the order line %d", gBackorderMove, got, gLine3)
	}
	if got := m2oIDOrZero(h.odooRecordField(t, "stock.move", oBackorderMove, "sale_line_id")); got != oLine3 {
		t.Errorf("reference backorder move %d sale_line_id = %d, want the order line %d", oBackorderMove, got, oLine3)
	}
	h.writeModelRPC(t, "godo", "stock.move", gBackorderMove, map[string]interface{}{"quantity": 3.0})
	h.writeModelRPC(t, "reference", "stock.move", oBackorderMove, map[string]interface{}{"quantity": 3.0})
	h.runPickingMethod(t, "stock.picking", "button_validate", gBackorder3, oBackorder3)
	h.compareReceiptState(t, "backorder button_validate", gBackorder3, oBackorder3, "done")
	h.compareMoveStates(t, "backorder button_validate", gBackorder3, oBackorder3, []string{"done"})

	gDeliveredFinal := h.godoRecordField(t, "sale.order.line", gLine3, "qty_delivered")
	oDeliveredFinal := h.odooRecordField(t, "sale.order.line", oLine3, "qty_delivered")
	if g, _ := numericFrom(gDeliveredFinal); g != 5 {
		t.Errorf("godo sale.order.line %d qty_delivered after the backorder delivery = %v, want 5", gLine3, gDeliveredFinal)
	}
	if o, _ := numericFrom(oDeliveredFinal); o != 5 {
		t.Errorf("reference sale.order.line %d qty_delivered after the backorder delivery = %v, want 5", oLine3, oDeliveredFinal)
	}
	t.Logf("equivalent: backorder button_validate -> qty_delivered 5 (godo %v, reference %v)", gDeliveredFinal, oDeliveredFinal)

	// Step 8: a return that only corrects stock. stock_account defaults the
	// wizard line to_refund true, but the operator may clear it so the goods
	// come back without adjusting the order; the return move then carries
	// to_refund false and must not lower qty_delivered. Return the backorder's
	// 3 units.
	gWizard3b = h.godoCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": gBackorder3})
	oWizard3b = h.odooCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": oBackorder3})
	gNoRefundLines := h.returnWizardLineIDs(t, true, gWizard3b)
	oNoRefundLines := h.returnWizardLineIDs(t, false, oWizard3b)
	if len(gNoRefundLines) != 1 || len(oNoRefundLines) != 1 {
		t.Fatalf("to_refund false return wizard lines: godo %d, reference %d, want 1 each", len(gNoRefundLines), len(oNoRefundLines))
	}
	// The wizard line still defaults true; the operator clears it on both sides.
	if got, ok := h.godoRecordField(t, "stock.return.picking.line", gNoRefundLines[0], "to_refund").(bool); !ok || !got {
		t.Errorf("godo to_refund false wizard line %d to_refund = %v, want the default true", gNoRefundLines[0], got)
	}
	if got, ok := h.odooRecordField(t, "stock.return.picking.line", oNoRefundLines[0], "to_refund").(bool); !ok || !got {
		t.Errorf("reference to_refund false wizard line %d to_refund = %v, want the default true", oNoRefundLines[0], got)
	}
	h.writeReturnLineQuantity(t, true, gNoRefundLines[0], 3.0)
	h.writeReturnLineQuantity(t, false, oNoRefundLines[0], 3.0)
	h.writeModelRPC(t, "godo", "stock.return.picking.line", gNoRefundLines[0], map[string]interface{}{"to_refund": false})
	h.writeModelRPC(t, "reference", "stock.return.picking.line", oNoRefundLines[0], map[string]interface{}{"to_refund": false})

	gResult3, gClass3, err := h.godoExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{gWizard3b}}, nil)
	if err != nil {
		t.Fatalf("godo action_create_returns (to_refund false) transport failure: %v", err)
	}
	if gClass3 != nil {
		t.Fatalf("godo action_create_returns (to_refund false) failed: %s: %s", gClass3.Name, gClass3.Message)
	}
	gAction3, ok := gResult3.(map[string]interface{})
	if !ok {
		t.Fatalf("godo action_create_returns (to_refund false) returned %T (%v), want the return action mapping", gResult3, gResult3)
	}
	gReturn3 = asInt64(gAction3["res_id"])
	oResult3, oClass3, err := h.odooExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{oWizard3b}}, nil)
	if err != nil {
		t.Fatalf("reference action_create_returns (to_refund false) transport failure: %v", err)
	}
	if oClass3 != nil {
		t.Fatalf("reference action_create_returns (to_refund false) failed: %s: %s", oClass3.Name, oClass3.Message)
	}
	oAction3, ok := oResult3.(map[string]interface{})
	if !ok {
		t.Fatalf("reference action_create_returns (to_refund false) returned %T (%v), want the return action mapping", oResult3, oResult3)
	}
	oReturn3 = asInt64(oAction3["res_id"])
	if gReturn3 == 0 || oReturn3 == 0 {
		t.Fatalf("to_refund false action_create_returns res_id: godo %d, reference %d, want the new transfer on both", gReturn3, oReturn3)
	}
	h.writeModelRPC(t, "godo", "stock.picking", gReturn3, map[string]interface{}{"name": partialName + "-BACK-RET"})
	h.writeModelRPC(t, "reference", "stock.picking", oReturn3, map[string]interface{}{"name": partialName + "-BACK-RET"})

	// The created return move carries the cleared flag on both systems, even
	// though it copies a delivery move whose to_refund is false.
	gReturnMove3, _ := h.singleMoveLink(t, true, gReturn3)
	oReturnMove3, _ := h.singleMoveLink(t, false, oReturn3)
	if got, ok := h.godoRecordField(t, "stock.move", gReturnMove3, "to_refund").(bool); !ok || got {
		t.Errorf("godo to_refund false return move %d to_refund = %v, want false", gReturnMove3, got)
	}
	if got, ok := h.odooRecordField(t, "stock.move", oReturnMove3, "to_refund").(bool); !ok || got {
		t.Errorf("reference to_refund false return move %d to_refund = %v, want false", oReturnMove3, got)
	}

	h.runPickingMethod(t, "stock.picking", "button_validate", gReturn3, oReturn3)
	h.compareReceiptState(t, "sale return to_refund false button_validate", gReturn3, oReturn3, "done")
	h.compareMoveStates(t, "sale return to_refund false button_validate", gReturn3, oReturn3, []string{"done"})

	gDeliveredNoRefund := h.godoRecordField(t, "sale.order.line", gLine3, "qty_delivered")
	oDeliveredNoRefund := h.odooRecordField(t, "sale.order.line", oLine3, "qty_delivered")
	if g, _ := numericFrom(gDeliveredNoRefund); g != 5 {
		t.Errorf("godo sale.order.line %d qty_delivered after a to_refund false return = %v, want 5", gLine3, gDeliveredNoRefund)
	}
	if o, _ := numericFrom(oDeliveredNoRefund); o != 5 {
		t.Errorf("reference sale.order.line %d qty_delivered after a to_refund false return = %v, want 5", oLine3, oDeliveredNoRefund)
	}
	t.Logf("equivalent: to_refund false return -> qty_delivered stays 5 (godo %v, reference %v)", gDeliveredNoRefund, oDeliveredNoRefund)

	t.Logf("ZQ7 leftovers in the pinned reference: done delivery %d (%s), done return %d (%s), "+
		"done partial receipt %d (%s), done partial delivery %d (%s), done backorder %d (%s), "+
		"done to_refund false return %d (%s) and archived product %d (%s)",
		oPicking2, oDeliveryOutName, oReturn2, oDeliveryOutName+"-RET",
		oReceipt3, receipt3Name, oPicking3, partialName, oBackorder3, partialName+"-BACK",
		oReturn3, partialName+"-BACK-RET", oProduct, productName)
}

// outgoingNamePattern is the name form both systems give a transfer of the
// outgoing operation type: its sequence prefix and a five-digit counter.
var outgoingNamePattern = regexp.MustCompile(`^WH/OUT/\d{5}$`)

// godoSaleDeliveries lists godo's transfers whose origin is the order name.
func (h *diffHarness) godoSaleDeliveries(t *testing.T, orderName string) []map[string]interface{} {
	t.Helper()
	return h.godoSearchRecords(t, "stock.picking", []interface{}{[]interface{}{"origin", "=", orderName}},
		[]interface{}{"id", "name", "state", "partner_id", "picking_type_id", "location_id", "location_dest_id"}, 10, "id asc")
}

// odooSaleDeliveries lists the reference's transfers whose origin is the order
// name.
func (h *diffHarness) odooSaleDeliveries(t *testing.T, orderName string) []map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.picking", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"origin", "=", orderName}}},
		map[string]interface{}{"fields": []interface{}{"id", "name", "state", "partner_id", "picking_type_id", "location_id", "location_dest_id"}}, &rows); err != nil {
		t.Fatalf("reference search_read stock.picking by origin %q: %v", orderName, err)
	}
	return rows
}

// godoSearchSaleLines runs a search on godo sale.order.line with the given
// domain. The suite uses it to prove qty_delivered is a stored column a domain
// can filter on, not a value only a read materialises.
func (h *diffHarness) godoSearchSaleLines(t *testing.T, domain []interface{}) []map[string]interface{} {
	t.Helper()
	return h.godoSearchRecords(t, "sale.order.line", domain,
		[]interface{}{"id", "qty_delivered"}, 10, "id asc")
}

// odooSearchSaleLines is the reference counterpart of godoSearchSaleLines.
func (h *diffHarness) odooSearchSaleLines(t *testing.T, domain []interface{}) []map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "sale.order.line", "search_read",
		[]interface{}{domain},
		map[string]interface{}{"fields": []interface{}{"id", "qty_delivered"}}, &rows); err != nil {
		t.Fatalf("reference search_read sale.order.line: %v", err)
	}
	return rows
}

// godoOrderName reads a godo sale.order's name.
func (h *diffHarness) godoOrderName(t *testing.T, id int64) string {
	t.Helper()
	name, _ := h.godoRecordField(t, "sale.order", id, "name").(string)
	if name == "" {
		t.Fatalf("godo sale.order %d has no name", id)
	}
	return name
}

// odooOrderName reads a reference sale.order's name.
func (h *diffHarness) odooOrderName(t *testing.T, id int64) string {
	t.Helper()
	name, _ := h.odooRecordField(t, "sale.order", id, "name").(string)
	if name == "" {
		t.Fatalf("reference sale.order %d has no name", id)
	}
	return name
}

// godoRecordField reads one field of one godo record.
func (h *diffHarness) godoRecordField(t *testing.T, model string, id int64, field string) interface{} {
	t.Helper()
	rows := h.godoSearchRecords(t, model, []interface{}{[]interface{}{"id", "=", id}}, []interface{}{"id", field}, 1, "id asc")
	if len(rows) != 1 {
		t.Fatalf("godo %s %d not found", model, id)
	}
	return rows[0][field]
}

// odooRecordField reads one field of one reference record.
func (h *diffHarness) odooRecordField(t *testing.T, model string, id int64, field string) interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, "read", []interface{}{[]interface{}{id}},
		map[string]interface{}{"fields": []interface{}{field}}, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("reference read %s %d.%s: %v (%d rows)", model, id, field, err, len(rows))
	}
	return rows[0][field]
}

// firstMoveID returns the id of a transfer's first stock.move on either side.
func (h *diffHarness) firstMoveID(t *testing.T, side string, pickingID int64) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"picking_id", "=", pickingID}}
	if side == "godo" {
		rows := h.godoSearchRecords(t, "stock.move", domain, []interface{}{"id"}, 1, "id asc")
		if len(rows) == 0 {
			t.Fatalf("godo transfer %d has no moves", pickingID)
		}
		return asInt64(rows[0]["id"])
	}
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.move", "search_read", []interface{}{domain},
		map[string]interface{}{"fields": []interface{}{"id"}, "limit": 1, "order": "id asc"}, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("reference transfer %d moves: %v (%d rows)", pickingID, err, len(rows))
	}
	return asInt64(rows[0]["id"])
}
