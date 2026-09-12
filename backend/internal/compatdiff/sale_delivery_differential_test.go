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
	)
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// Cancel first (a confirmed order and its reserved transfer cannot be
		// removed otherwise), then drop the transfers, the order and the seeds.
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, nil)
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
	gProduct, _, _ = h.godoCreateStorableProduct(t, productName)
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
	// is what the reference call passes here. godo has no wizard (recorded
	// divergence) and cancels directly.
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, nil); err != nil || class != nil {
		t.Fatalf("godo sale.order action_cancel: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("reference sale.order action_cancel: %v %+v", err, class)
	}
	h.compareReceiptState(t, "sale order action_cancel", gPickingID, oPickingID, "cancel")
	h.compareMoveStates(t, "sale order action_cancel", gPickingID, oPickingID, []string{"cancel"})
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
