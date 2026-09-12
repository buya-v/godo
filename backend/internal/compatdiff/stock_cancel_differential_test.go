package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential check for APP-STOCK-001: stock.picking.action_cancel, the
// workflow method the delivery differential left unimplemented in godo.
//
// The scenario chains onto a 5-unit receipt and then cancels transfers in each
// state the reference distinguishes:
//
//   - a done transfer: action_cancel raises odoo.exceptions.UserError on both
//     sides and leaves the picking and its move done
//   - a draft delivery: both sides return true, the picking and its move read
//     cancel, no reservation was held, and on-hand is unchanged
//   - a confirmed delivery that reserved 3 of the 5 on hand: cancelling releases
//     the reservation (reserved_quantity 0) and leaves on-hand at 5; a second
//     action_cancel is an idempotent no-op that still returns true
//   - a delivery reserved only partly (10 demanded against 5 on hand): both
//     sides reserve 5, the move reads partially_available, and cancelling
//     releases all 5 and marks everything cancel
//
// Cleanup note: the receipt is done and cannot be unlinked on either side, so it
// stays behind prefixed ZQ7 and is listed in the APP-STOCK-001 MATRIX evidence
// together with the archived product. Cancelled transfers are deletable and are
// unlinked on both sides.
func TestStockCancelDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping stock cancel differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
		t.Skipf("godo at %s does not expose stock.picking; skipping cancel differential", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("%s-Stock-Cancel-%s", seedPrefix, suffix)
	inName := fmt.Sprintf("%s/IN/%s", seedPrefix, suffix)
	draftName := fmt.Sprintf("%s/CANCEL-DRAFT/%s", seedPrefix, suffix)
	resName := fmt.Sprintf("%s/CANCEL-RESERVED/%s", seedPrefix, suffix)
	partName := fmt.Sprintf("%s/CANCEL-PARTLY/%s", seedPrefix, suffix)

	var (
		gProduct, oProduct int64
		gReceipt, oReceipt int64
		gDraft, oDraft     int64
		gRes, oRes         int64
		gPart, oPart       int64
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// The done receipt cannot be unlinked on either side; leave it (it is
		// the ZQ7 leftover listed in the MATRIX evidence). Cancelled transfers
		// are removable.
		for _, oID := range []int64{oDraft, oRes, oPart} {
			if oID != 0 {
				h.odooUnlinkModel(t, "stock.picking", oID)
			}
		}
		for _, gID := range []int64{gDraft, gRes, gPart} {
			if gID != 0 {
				h.godoDeleteModel(t, "stock.picking", gID)
			}
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	// Step 1: a product on both systems. The is_storable divergence is the same
	// one the receipt and delivery differentials record.
	gProduct, gStorable, gStorableField := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	switch {
	case !gStorableField:
		t.Logf("divergent: create storable product -> reference is_storable=true, godo product.product has no is_storable field; continuing with the cancel comparison")
	case gStorable != true:
		t.Fatalf("is_storable diverges: godo %v != reference true", gStorable)
	}

	// Step 2: a 5-unit receipt so the deliveries have stock to reserve.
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
	h.compareReceiptState(t, "receipt button_validate", gReceipt, oReceipt, "done")
	h.compareMoveStates(t, "receipt button_validate", gReceipt, oReceipt, []string{"done"})
	h.compareOnHand(t, "receipt button_validate", gProduct, oProduct, 5.0)

	// Step 3: cancelling a done transfer. The reference refuses because the move
	// already moved goods; both sides raise UserError and keep the transfer done.
	h.compareCancelUserError(t, "done receipt action_cancel", gReceipt, oReceipt)
	h.compareReceiptState(t, "done receipt action_cancel", gReceipt, oReceipt, "done")
	h.compareMoveStates(t, "done receipt action_cancel", gReceipt, oReceipt, []string{"done"})
	h.compareReserved(t, "done receipt action_cancel", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "done receipt action_cancel", gProduct, oProduct, 5.0)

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

	// Step 4: cancelling a draft delivery. No reservation is held, so cancel
	// only flips the transfer and its move; on-hand is untouched.
	oDraft = h.odooCreatePickingWithMove(t, draftName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gDraft = h.godoCreatePickingWithMove(t, draftName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	h.compareReceiptState(t, "draft delivery create", gDraft, oDraft, "draft")
	h.compareMoveStates(t, "draft delivery create", gDraft, oDraft, []string{"draft"})
	h.runPickingMethod(t, "stock.picking", "action_cancel", gDraft, oDraft)
	h.compareReceiptState(t, "draft delivery action_cancel", gDraft, oDraft, "cancel")
	h.compareMoveStates(t, "draft delivery action_cancel", gDraft, oDraft, []string{"cancel"})
	h.compareReserved(t, "draft delivery action_cancel", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "draft delivery action_cancel", gProduct, oProduct, 5.0)

	// Step 5: cancelling a confirmed delivery that reserved 3. Cancelling
	// releases the reservation and must be idempotent.
	oRes = h.odooCreatePickingWithMove(t, resName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gRes = h.godoCreatePickingWithMove(t, resName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gRes, oRes)
	h.compareReceiptState(t, "reserved delivery action_confirm", gRes, oRes, "assigned")
	h.compareMoveStates(t, "reserved delivery action_confirm", gRes, oRes, []string{"assigned"})
	h.compareReserved(t, "reserved delivery action_confirm", gProduct, oProduct, 3.0)

	h.runPickingMethod(t, "stock.picking", "action_cancel", gRes, oRes)
	h.compareReceiptState(t, "reserved delivery action_cancel", gRes, oRes, "cancel")
	h.compareMoveStates(t, "reserved delivery action_cancel", gRes, oRes, []string{"cancel"})
	h.compareReserved(t, "reserved delivery action_cancel", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "reserved delivery action_cancel", gProduct, oProduct, 5.0)

	// Step 6: a second cancel of an already cancelled transfer is a no-op.
	h.runPickingMethod(t, "stock.picking", "action_cancel", gRes, oRes)
	h.compareReceiptState(t, "reserved delivery action_cancel (idempotent)", gRes, oRes, "cancel")
	h.compareMoveStates(t, "reserved delivery action_cancel (idempotent)", gRes, oRes, []string{"cancel"})
	h.compareReserved(t, "reserved delivery action_cancel (idempotent)", gProduct, oProduct, 0.0)

	// Step 7: a delivery that can only be partly reserved. Both sides hold 5 and
	// mark the move partially_available; cancelling releases all of it.
	oPart = h.odooCreatePickingWithMove(t, partName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 10.0)
	gPart = h.godoCreatePickingWithMove(t, partName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 10.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gPart, oPart)
	h.compareReceiptState(t, "partly reserved delivery action_confirm", gPart, oPart, "assigned")
	h.compareMoveStates(t, "partly reserved delivery action_confirm", gPart, oPart, []string{"partially_available"})
	h.compareReserved(t, "partly reserved delivery action_confirm", gProduct, oProduct, 5.0)

	h.runPickingMethod(t, "stock.picking", "action_cancel", gPart, oPart)
	h.compareReceiptState(t, "partly reserved delivery action_cancel", gPart, oPart, "cancel")
	h.compareMoveStates(t, "partly reserved delivery action_cancel", gPart, oPart, []string{"cancel"})
	h.compareReserved(t, "partly reserved delivery action_cancel", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "partly reserved delivery action_cancel", gProduct, oProduct, 5.0)

	t.Logf("ZQ7 leftovers in the pinned reference: done receipt %d (%s) and archived product %d (%s); "+
		"the draft, reserved and partly reserved deliveries were cancelled and unlinked. All recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence",
		oReceipt, inName, oProduct, name)
}

// compareCancelUserError asserts action_cancel of a done transfer raises
// odoo.exceptions.UserError on both systems.
func (h *diffHarness) compareCancelUserError(t *testing.T, step string, gID, oID int64) {
	t.Helper()
	_, gClass, err := h.godoExecuteKW(t, "stock.picking", "action_cancel", []interface{}{[]interface{}{gID}}, nil)
	if err != nil {
		t.Fatalf("godo action_cancel transport failure on %s: %v", step, err)
	}
	if gClass == nil {
		t.Fatalf("godo action_cancel on %s did not raise; the reference refuses a done transfer", step)
	}
	_, oClass, err := h.odooExecuteKW(t, "stock.picking", "action_cancel", []interface{}{[]interface{}{oID}}, nil)
	if err != nil {
		t.Fatalf("reference action_cancel transport failure on %s: %v", step, err)
	}
	if oClass == nil {
		t.Fatalf("reference action_cancel on %s did not raise, want odoo.exceptions.UserError", step)
	}
	if oClass.Name != "odoo.exceptions.UserError" {
		t.Fatalf("reference action_cancel on %s raised %s, want odoo.exceptions.UserError", step, oClass.Name)
	}
	if gClass.Name != oClass.Name {
		t.Fatalf("action_cancel error class on %s diverges: godo %s != reference %s", step, gClass.Name, oClass.Name)
	}
	t.Logf("equivalent: %s raises %s on both systems", step, gClass.Name)
}
