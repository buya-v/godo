package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential check for APP-STOCK-001: the outgoing-delivery slice that the
// receipt-only test left out.
//
// The scenario chains onto a 5-unit receipt and then drives an outgoing
// delivery of 3, the amount the reference reserves:
//
//   - after action_confirm the source quant holds reserved_quantity 3 and both
//     sides read the picking assigned and the move assigned
//   - action_assign (Check Availability) leaves those unchanged
//   - button_validate consumes the reservation, marks both sides done, and
//     leaves 2 on hand
//
// It then delivers more than is on hand (10 against the remaining 2):
//
//   - both sides reserve all 2 available and the move reads partially_available
//   - the reference's button_validate does not complete the transfer; it returns
//     a stock.backorder.confirmation action and leaves the picking assigned.
//     godo has no backorder wizard, so it leaves the transfer ready too and
//     returns true. That return value is recorded as a divergence.
//
// Cleanup note: the receipt and the fully validated delivery are done and cannot
// be unlinked on either side. They stay behind, prefixed ZQ7, and are listed in
// the APP-STOCK-001 MATRIX evidence together with the archived product. The
// partially reserved delivery is deletable: the test deletes it on both sides
// and checks that the deletion frees its reservation.
func TestStockDeliveryDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping stock delivery differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the stock module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "stock.picking", "fields_get",
		[]interface{}{[]interface{}{"state"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no stock.picking model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the stock module installed", refDB, err)
	}
	if !h.godoHasModel(t, "stock.picking") {
		t.Skipf("godo at %s does not expose stock.picking; skipping delivery differential", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("%s-Stock-Delivery-%s", seedPrefix, suffix)
	inName := fmt.Sprintf("%s/IN/%s", seedPrefix, suffix)
	outName := fmt.Sprintf("%s/OUT/%s", seedPrefix, suffix)
	overName := fmt.Sprintf("%s/OVER/%s", seedPrefix, suffix)

	var (
		gProduct, oProduct        int64
		gReceipt, oReceipt        int64
		gNoStock, oNoStock        int64
		gDelivery, oDelivery      int64
		gOver, oOver              int64
		receiptDone, deliveryDone bool
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// Done pickings cannot be unlinked; leave them (they are the ZQ7
		// leftovers listed in the MATRIX evidence). Anything not done is removed.
		if !receiptDone {
			if oReceipt != 0 {
				h.odooUnlinkModel(t, "stock.picking", oReceipt)
			}
			if gReceipt != 0 {
				h.godoDeleteModel(t, "stock.picking", gReceipt)
			}
		}
		if !deliveryDone {
			if oDelivery != 0 {
				h.odooUnlinkModel(t, "stock.picking", oDelivery)
			}
			if gDelivery != 0 {
				h.godoDeleteModel(t, "stock.picking", gDelivery)
			}
		}
		if oNoStock != 0 {
			h.odooUnlinkModel(t, "stock.picking", oNoStock)
		}
		if gNoStock != 0 {
			h.godoDeleteModel(t, "stock.picking", gNoStock)
		}
		if oOver != 0 {
			h.odooUnlinkModel(t, "stock.picking", oOver)
		}
		if gOver != 0 {
			h.godoDeleteModel(t, "stock.picking", gOver)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	// Step 1: a product on both systems. The is_storable divergence is the same
	// one the receipt differential records; the delivery comparison does not
	// depend on it.
	gProduct, gStorable, gStorableField := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	switch {
	case !gStorableField:
		t.Logf("divergent: create storable product -> reference is_storable=true, godo product.product has no is_storable field; continuing with the delivery comparison")
	case gStorable != true:
		t.Fatalf("is_storable diverges: godo %v != reference true", gStorable)
	}

	// The reference's outgoing type points at the internal stock as source and
	// the customer location as destination; godo seeds the source but leaves the
	// destination to be resolved. Resolve both up front so the no-stock check
	// below runs while the product is still empty, and reuse them for the real
	// delivery after the receipt.
	oOutType := h.odooPickingType(t, "outgoing")
	oOutSrc := m2oIDOrZero(oOutType["default_location_src_id"])
	oOutDst := m2oIDOrZero(oOutType["default_location_dest_id"])
	gOutType := h.godoPickingType(t, "outgoing")
	gOutSrc := m2oIDOrZero(gOutType["default_location_src_id"])
	if gOutSrc == 0 {
		gOutSrc = h.godoLocationByUsage(t, "internal")
	}
	gOutDst := m2oIDOrZero(gOutType["default_location_dest_id"])
	if gOutDst == 0 {
		gOutDst = h.godoLocationByUsage(t, "customer")
	}
	if oOutSrc == 0 || oOutDst == 0 || gOutSrc == 0 || gOutDst == 0 {
		t.Fatalf("could not resolve delivery locations: odoo(%d->%d) godo(%d->%d)", oOutSrc, oOutDst, gOutSrc, gOutDst)
	}

	// Step 1b: validating an outgoing delivery of a product with nothing on hand.
	// action_confirm leaves the move confirmed (nothing to reserve), and
	// button_validate must then refuse: the reference raises UserError "no
	// quantities are reserved" and leaves the transfer confirmed rather than
	// shipping zero. godo used to return true and leave it unchanged.
	noStockName := fmt.Sprintf("%s/NOSTOCK/%s", seedPrefix, suffix)
	oNoStock = h.odooCreatePickingWithMove(t, noStockName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gNoStock = h.godoCreatePickingWithMove(t, noStockName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gNoStock, oNoStock)
	h.compareReceiptState(t, "no-stock delivery action_confirm", gNoStock, oNoStock, "confirmed")
	h.compareMoveStates(t, "no-stock delivery action_confirm", gNoStock, oNoStock, []string{"confirmed"})
	h.compareReserved(t, "no-stock delivery action_confirm", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "no-stock delivery action_confirm", gProduct, oProduct, 0.0)

	h.compareValidateWithoutReservationError(t, "no-stock delivery button_validate", gNoStock, oNoStock)
	h.compareReceiptState(t, "no-stock delivery button_validate", gNoStock, oNoStock, "confirmed")
	h.compareMoveStates(t, "no-stock delivery button_validate", gNoStock, oNoStock, []string{"confirmed"})
	h.compareReserved(t, "no-stock delivery button_validate", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "no-stock delivery button_validate", gProduct, oProduct, 0.0)

	// The refused delivery is not done, so unlike the receipt and the real
	// delivery it can be deleted on both sides, leaving no reference leftover.
	if _, gClass, err := h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gNoStock}}, nil); err != nil || gClass != nil {
		t.Fatalf("godo unlink of the no-stock delivery: %v %+v", err, gClass)
	}
	gNoStock = 0
	if _, oClass, err := h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oNoStock}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference unlink of the no-stock delivery: %v %+v", err, oClass)
	}
	oNoStock = 0

	// Step 2: a 5-unit receipt so the delivery has stock to reserve.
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
	oReceipt = h.odooCreatePickingWithMove(t, inName, m2oIDOrZero(oInType["id"]), oInSrc, oInDst, oProduct, 5.0)
	gReceipt = h.godoCreatePickingWithMove(t, inName, m2oIDOrZero(gInType["id"]), gInSrc, gInDst, gProduct, 5.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gReceipt, oReceipt)
	h.runPickingMethod(t, "stock.picking", "button_validate", gReceipt, oReceipt)
	receiptDone = true
	h.compareReceiptState(t, "receipt button_validate", gReceipt, oReceipt, "done")
	h.compareMoveStates(t, "receipt button_validate", gReceipt, oReceipt, []string{"done"})
	h.compareOnHand(t, "receipt button_validate", gProduct, oProduct, 5.0)

	// Step 3: an outgoing delivery of 3, reusing the locations resolved above.
	oDelivery = h.odooCreatePickingWithMove(t, outName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gDelivery = h.godoCreatePickingWithMove(t, outName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	h.compareReceiptState(t, "delivery create", gDelivery, oDelivery, "draft")
	h.compareMoveStates(t, "delivery create", gDelivery, oDelivery, []string{"draft"})

	// Step 4: confirm reserves the 3 units: both moves assigned and the source
	// quant reserved_quantity 3.
	h.runPickingMethod(t, "stock.picking", "action_confirm", gDelivery, oDelivery)
	h.compareReceiptState(t, "delivery action_confirm", gDelivery, oDelivery, "assigned")
	h.compareMoveStates(t, "delivery action_confirm", gDelivery, oDelivery, []string{"assigned"})
	h.compareReserved(t, "delivery action_confirm", gProduct, oProduct, 3.0)

	// Step 5: action_assign is idempotent here; the reservation is unchanged.
	h.runPickingMethod(t, "stock.picking", "action_assign", gDelivery, oDelivery)
	h.compareReceiptState(t, "delivery action_assign", gDelivery, oDelivery, "assigned")
	h.compareMoveStates(t, "delivery action_assign", gDelivery, oDelivery, []string{"assigned"})
	h.compareReserved(t, "delivery action_assign", gProduct, oProduct, 3.0)

	// Step 6: validate consumes the reservation and ships the goods, leaving 2.
	h.runPickingMethod(t, "stock.picking", "button_validate", gDelivery, oDelivery)
	deliveryDone = true
	h.compareReceiptState(t, "delivery button_validate", gDelivery, oDelivery, "done")
	h.compareMoveStates(t, "delivery button_validate", gDelivery, oDelivery, []string{"done"})
	h.compareOnHand(t, "delivery button_validate", gProduct, oProduct, 2.0)
	h.compareReserved(t, "delivery button_validate", gProduct, oProduct, 0.0)

	// Step 7: delivering more than is on hand. Both sides reserve the 2 that are
	// left and mark the move partially available; godo must not over-reserve.
	oOver = h.odooCreatePickingWithMove(t, overName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 10.0)
	gOver = h.godoCreatePickingWithMove(t, overName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 10.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gOver, oOver)
	h.compareReceiptState(t, "over-delivery action_confirm", gOver, oOver, "assigned")
	h.compareMoveStates(t, "over-delivery action_confirm", gOver, oOver, []string{"partially_available"})
	h.compareReserved(t, "over-delivery action_confirm", gProduct, oProduct, 2.0)

	h.runPickingMethod(t, "stock.picking", "action_assign", gOver, oOver)
	h.compareReceiptState(t, "over-delivery action_assign", gOver, oOver, "assigned")
	h.compareMoveStates(t, "over-delivery action_assign", gOver, oOver, []string{"partially_available"})
	h.compareReserved(t, "over-delivery action_assign", gProduct, oProduct, 2.0)

	// Step 8: validating an under-reserved delivery. The reference returns the
	// backorder wizard action and leaves the transfer ready; godo leaves it
	// ready and returns true because it has no wizard.
	gResult, gClass, err := h.godoExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{gOver}}, nil)
	if err != nil {
		t.Fatalf("godo button_validate transport failure on the over-delivery: %v", err)
	}
	if gClass != nil {
		t.Fatalf("godo button_validate on the over-delivery failed: %s: %s", gClass.Name, gClass.Message)
	}
	oResult, oClass, err := h.odooExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{oOver}}, nil)
	if err != nil {
		t.Fatalf("reference button_validate transport failure on the over-delivery: %v", err)
	}
	if oClass != nil {
		t.Fatalf("reference button_validate on the over-delivery failed: %s: %s", oClass.Name, oClass.Message)
	}
	overAction, ok := oResult.(map[string]interface{})
	if !ok {
		t.Fatalf("reference button_validate on the over-delivery returned %T (%v), want the backorder action mapping", oResult, oResult)
	}
	if overAction["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("reference button_validate on the over-delivery opened %v, want stock.backorder.confirmation", overAction["res_model"])
	}
	t.Logf("divergent: button_validate of an under-reserved delivery -> reference returns the %v action and leaves the transfer ready; godo returns %v and leaves it ready (no backorder wizard)", overAction["res_model"], gResult)

	h.compareReceiptState(t, "over-delivery button_validate", gOver, oOver, "assigned")
	h.compareMoveStates(t, "over-delivery button_validate", gOver, oOver, []string{"partially_available"})
	h.compareOnHand(t, "over-delivery button_validate", gProduct, oProduct, 2.0)
	h.compareReserved(t, "over-delivery button_validate", gProduct, oProduct, 2.0)

	// Step 9: deleting the partly reserved delivery frees its reservation on
	// both systems. The reference cancels the moves before unlinking them;
	// godo's unlink releases what the open moves hold.
	unlinkedOver := oOver
	if _, gClass, err = h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gOver}}, nil); err != nil || gClass != nil {
		t.Fatalf("godo unlink of the partly reserved delivery: %v %+v", err, gClass)
	}
	gOver = 0
	if _, oClass, err = h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oOver}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference unlink of the partly reserved delivery: %v %+v", err, oClass)
	}
	oOver = 0
	h.compareReserved(t, "over-delivery unlink", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "over-delivery unlink", gProduct, oProduct, 2.0)

	t.Logf("ZQ7 leftovers in the pinned reference: done receipt %d (%s), done delivery %d (%s), archived product %d (%s); "+
		"the partially reserved delivery %d (%s) and the no-stock delivery %s were unlinked. All recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence",
		oReceipt, inName, oDelivery, outName, oProduct, name, unlinkedOver, overName, noStockName)
}

// godoCreatePickingWithMove creates a picking and its single move over REST;
// godo has no nested create, so the move is a second call.
func (h *diffHarness) godoCreatePickingWithMove(t *testing.T, name string, typeID, src, dst, productID int64, qty float64) int64 {
	t.Helper()
	pickingID := h.godoCreateModel(t, "stock.picking", map[string]interface{}{
		"name": name, "picking_type_id": typeID,
		"location_id": src, "location_dest_id": dst,
	})
	h.godoCreateModel(t, "stock.move", map[string]interface{}{
		"name": name, "product_id": productID, "product_uom_qty": qty,
		"location_id": src, "location_dest_id": dst, "picking_id": pickingID,
	})
	return pickingID
}

// odooCreatePickingWithMove creates a reference picking with one move.
func (h *diffHarness) odooCreatePickingWithMove(t *testing.T, name string, typeID, src, dst, productID int64, qty float64) int64 {
	t.Helper()
	return h.odooCreateModel(t, "stock.picking", map[string]interface{}{
		"name": name, "picking_type_id": typeID,
		"location_id": src, "location_dest_id": dst,
		"move_ids_without_package": []interface{}{[]interface{}{0, 0, map[string]interface{}{
			"name": name, "product_id": productID, "product_uom_qty": qty,
			"location_id": src, "location_dest_id": dst,
		}}},
	})
}

// compareOnHand asserts the reference's qty_available is want and that godo's
// internal quant total matches it.
func (h *diffHarness) compareOnHand(t *testing.T, step string, gProduct, oProduct int64, want float64) {
	t.Helper()
	oOnHand := h.odooOnHand(t, oProduct)
	if oOnHand != want {
		t.Fatalf("reference qty_available after %s = %v, want %v", step, oOnHand, want)
	}
	gOnHand := h.godoOnHand(t, gProduct)
	if gOnHand != oOnHand {
		t.Fatalf("on-hand after %s diverges: godo %v != reference %v", step, gOnHand, oOnHand)
	}
	t.Logf("equivalent: on-hand after %s -> %.1f on both systems", step, gOnHand)
}

// compareReserved asserts the reference's internal reserved_quantity is want and
// that godo's reservable quant total matches it.
func (h *diffHarness) compareReserved(t *testing.T, step string, gProduct, oProduct int64, want float64) {
	t.Helper()
	oReserved := h.odooReservedFor(t, oProduct)
	if oReserved != want {
		t.Fatalf("reference reserved_quantity after %s = %v, want %v", step, oReserved, want)
	}
	gReserved := h.godoReservedFor(t, gProduct)
	if gReserved != oReserved {
		t.Fatalf("reserved_quantity after %s diverges: godo %v != reference %v", step, gReserved, oReserved)
	}
	t.Logf("equivalent: reserved_quantity after %s -> %.1f on both systems", step, gReserved)
}

// godoReservedFor sums reserved_quantity across godo's internal and transit
// quants, the locations that can hold reservations.
func (h *diffHarness) godoReservedFor(t *testing.T, productID int64) float64 {
	t.Helper()
	reservable := map[int64]bool{}
	for _, loc := range h.godoSearchRecords(t, "stock.location",
		[]interface{}{}, []interface{}{"id", "usage"}, 1000, "id asc") {
		usage, _ := loc["usage"].(string)
		if usage == "internal" || usage == "transit" {
			reservable[asInt64(loc["id"])] = true
		}
	}
	var total float64
	for _, quant := range h.godoSearchRecords(t, "stock.quant",
		[]interface{}{[]interface{}{"product_id", "=", productID}},
		[]interface{}{"reserved_quantity", "location_id"}, 1000, "id asc") {
		if !reservable[m2oIDOrZero(quant["location_id"])] {
			continue
		}
		value, ok := numericFrom(quant["reserved_quantity"])
		if !ok {
			t.Fatalf("godo quant reserved_quantity is %T (%v), want a JSON number", quant["reserved_quantity"], quant["reserved_quantity"])
		}
		total += value
	}
	return total
}

// odooReservedFor sums the reference's reserved_quantity at internal locations,
// which is where its outgoing reservations live.
func (h *diffHarness) odooReservedFor(t *testing.T, productID int64) float64 {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.quant", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"product_id", "=", productID}, []interface{}{"location_id.usage", "=", "internal"}}},
		map[string]interface{}{"fields": []interface{}{"reserved_quantity"}, "limit": 1000}, &rows); err != nil {
		t.Fatalf("reference search_read stock.quant failed: %v", err)
	}
	var total float64
	for _, row := range rows {
		value, ok := numericFrom(row["reserved_quantity"])
		if !ok {
			t.Fatalf("reference reserved_quantity is %T (%v), want a JSON number", row["reserved_quantity"], row["reserved_quantity"])
		}
		total += value
	}
	return total
}

// compareValidateWithoutReservationError asserts button_validate of a confirmed
// outgoing transfer with nothing reserved is refused the same way on both
// systems: the reference raises odoo.exceptions.UserError with the
// _get_without_quantities_error_message text, and godo must raise the same class
// and message rather than returning true.
func (h *diffHarness) compareValidateWithoutReservationError(t *testing.T, step string, gID, oID int64) {
	t.Helper()
	gResult, gClass, err := h.godoExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{gID}}, nil)
	if err != nil {
		t.Fatalf("godo button_validate transport failure on %s: %v", step, err)
	}
	if gClass == nil {
		t.Fatalf("godo button_validate on %s returned %v, want odoo.exceptions.UserError", step, gResult)
	}
	oResult, oClass, err := h.odooExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{oID}}, nil)
	if err != nil {
		t.Fatalf("reference button_validate transport failure on %s: %v", step, err)
	}
	if oClass == nil {
		t.Fatalf("reference button_validate on %s returned %v, want odoo.exceptions.UserError", step, oResult)
	}
	if oClass.Name != "odoo.exceptions.UserError" {
		t.Fatalf("reference button_validate on %s raised %s, want odoo.exceptions.UserError", step, oClass.Name)
	}
	if gClass.Name != oClass.Name {
		t.Fatalf("button_validate error class on %s diverges: godo %s != reference %s", step, gClass.Name, oClass.Name)
	}
	if gClass.Message != oClass.Message {
		t.Fatalf("button_validate error message on %s diverges:\n godo:      %q\n reference: %q", step, gClass.Message, oClass.Message)
	}
	t.Logf("equivalent: %s raises %s (%q) on both systems", step, gClass.Name, gClass.Message)
}
