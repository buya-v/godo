package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestStockPickingSaleIDDifferential pins APP-ACC-001k: the stored many2one
// that lets a delivery transfer name the sale.order that launched it, the
// first link of the delivery_date chain (account.move.delivery_date <-
// sale.order.effective_date <- the order's done pickings).
//
// The probe of the pinned reference (godo_ref_apps, admin) measured
// stock.picking.sale_id as a stored many2one to sale.order labelled
// "Sales Order" (type many2one, relation sale.order, string "Sales Order",
// store true, required false); godo's transfer carried only the order name in
// the char `origin`, which is not a link. sale_stock sets BOTH fields when it
// launches the transfer, so origin keeps its existing value and sale_id is
// added alongside it.
//
// The test has two parts. First a fields_get comparison of stock.picking.sale_id
// on both sides (type, relation, label and store). Second a round trip: an order
// for a storable product is created on each system, each system runs its own
// action_confirm delivery flow, and the resulting outgoing transfer is asserted
// to point back at that order through sale_id, with origin still carrying the
// order name.
//
// sale.order.effective_date, account.move.delivery_date, sale.order.picking_ids
// as a computed one2many, returns, the backorder wizard and action_cancel are
// deliberately NOT implemented here and stay recorded as open.
func TestStockPickingSaleIDDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "stock.picking") || !h.godoHasModel(t, "sale.order") {
		t.Skip("godo does not expose stock.picking/sale.order; skipping sale_id differential")
	}
	if !h.odooModelInstalled("stock.picking") || !h.odooModelInstalled("sale.order") {
		t.Skip("pinned reference does not install stock.picking/sale.order; skipping sale_id differential")
	}

	// --- fields_get: the stored surface of the pointer field ---
	const (
		wantType     = "many2one"
		wantRelation = "sale.order"
		wantLabel    = "Sales Order"
	)
	gFields := h.bankStatementFieldSurface(t, "godo", "stock.picking")
	oFields := h.bankStatementFieldSurface(t, "reference", "stock.picking")
	gField, gOK := gFields["sale_id"]
	oField, oOK := oFields["sale_id"]
	if !gOK {
		t.Fatalf("godo stock.picking does not declare sale_id")
	}
	if !oOK {
		t.Fatalf("reference stock.picking does not declare sale_id")
	}
	if oType := bankStatementFieldType(oField); oType != wantType {
		t.Errorf("reference stock.picking.sale_id type = %q, want %q (the probe's fixed surface moved)", oType, wantType)
	}
	if gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField); gType != oType {
		t.Errorf("stock.picking.sale_id type diverges: godo %q != reference %q", gType, oType)
	}
	if gLabel, oLabel := bankStatementFieldString(gField), bankStatementFieldString(oField); gLabel != oLabel || gLabel != wantLabel {
		t.Errorf("stock.picking.sale_id label diverges: godo %q reference %q want %q", gLabel, oLabel, wantLabel)
	}
	if gRel, oRel := incotermWiringFieldRelation(gField), incotermWiringFieldRelation(oField); gRel != oRel || gRel != wantRelation {
		t.Errorf("stock.picking.sale_id relation diverges: godo %q reference %q want %q", gRel, oRel, wantRelation)
	}
	if gStore, oStore := incotermWiringFieldStore(gField), incotermWiringFieldStore(oField); gStore != oStore || !gStore {
		t.Errorf("stock.picking.sale_id store diverges: godo %v reference %v want true", gStore, oStore)
	}
	h.logBankStatementFieldDifference(t, "stock.picking", gFields, oFields)

	// --- round trip: confirm an order and follow the transfer back ---
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-SaleID-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-SaleID-Product-%s", seedPrefix, suffix)

	var (
		gPartner, oPartner int64
		gProduct, oProduct int64
		gOrder, oOrder     int64
		gLine, oLine       int64
		gOrderName         string
		oOrderName         string
		gPicking, oPicking int64
	)
	t.Cleanup(func() {
		// Cancel first (a confirmed order and its open transfer cannot be
		// removed otherwise), then drop the transfers, lines, orders, products
		// and seeds. The reference's action_cancel with disable_cancel_warning
		// takes the direct cancel path, as the other delivery suites do.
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
		// The transfers and lines are gone by now, so the products can be
		// removed outright rather than archived: no ZQ7 row of this item is
		// left behind on either side.
		if gProduct != 0 {
			h.godoDeleteModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
		}
		if productName != "" {
			for _, id := range h.searchIDsModel(t, "reference", "product.template",
				[]interface{}{[]interface{}{"name", "=", productName}}) {
				h.odooUnlinkModel(t, "product.template", id)
			}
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
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0})
	gOrderName = h.godoOrderName(t, gOrder)
	oOrderName = h.odooOrderName(t, oOrder)

	// Run each system's own delivery flow, then find the transfer it launched.
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	gPickings := h.godoSaleDeliveries(t, gOrderName)
	oPickings := h.odooSaleDeliveries(t, oOrderName)
	if len(gPickings) != 1 || len(oPickings) != 1 {
		t.Fatalf("transfers after action_confirm: godo %d, reference %d, want 1 each", len(gPickings), len(oPickings))
	}
	gPicking, oPicking = asInt64(gPickings[0]["id"]), asInt64(oPickings[0]["id"])

	// The transfer names its order through the stored many2one and still
	// carries the order name in origin.
	if got := m2oIDOrZero(h.godoRecordField(t, "stock.picking", gPicking, "sale_id")); got != gOrder {
		t.Errorf("godo transfer %d sale_id = %d, want the order %d", gPicking, got, gOrder)
	}
	if got := m2oIDOrZero(h.odooRecordField(t, "stock.picking", oPicking, "sale_id")); got != oOrder {
		t.Errorf("reference transfer %d sale_id = %d, want the order %d", oPicking, got, oOrder)
	}
	if got, _ := h.godoRecordField(t, "stock.picking", gPicking, "origin").(string); got != gOrderName {
		t.Errorf("godo transfer %d origin = %q, want the order name %q", gPicking, got, gOrderName)
	}
	if got, _ := h.odooRecordField(t, "stock.picking", oPicking, "origin").(string); got != oOrderName {
		t.Errorf("reference transfer %d origin = %q, want the order name %q", oPicking, got, oOrderName)
	}
	t.Logf("equivalent: order action_confirm -> transfer sale_id (godo %d->%d, reference %d->%d) and origin preserved",
		gPicking, gOrder, oPicking, oOrder)
}
