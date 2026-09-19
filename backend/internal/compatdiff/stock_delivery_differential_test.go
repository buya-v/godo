package compatdiff

import (
	"context"
	"encoding/json"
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
//   - button_validate does not complete the transfer: both return the
//     stock.backorder.confirmation action and leave the picking assigned
//   - the wizard's process choice completes the transfer with the 2 that were
//     reserved and leaves a confirmed backorder transfer holding the remaining
//     8, linked back through backorder_id; nothing is left on hand
//
// It then pins the wizard's other choice, process_cancel_backorder, on a
// 3-unit stock:
//
//   - a 5-unit over-delivery reserves the 3 and button_validate returns the
//     same wizard action
//   - process_cancel_backorder completes the transfer with those 3 and creates
//     no backorder; the original move keeps its full 5 demand and records only
//     3 done, and the picking is left with nothing on hand
//
// button_validate of a draft transfer is the reference's other half: it
// confirms the draft first, then writes every move that reserved nothing to its
// demand, so the transfer completes instead of raising the
// no-reserved-quantities error a confirmed transfer gets. The scenario pins
// that on a 7-unit stock (a draft over-delivery still reaches the backorder
// wizard because its reservation is non-zero, a draft delivery of 2 completes,
// and after everything is consumed a draft delivery of 3 with nothing on hand
// completes and drives the source quant negative).
//
// Cleanup note: the receipt, the two fully validated deliveries (the delivery
// of 3 and the over-delivery processed through the wizard), the two draft
// deliveries that completed (of 2 and of 3) and the two pickings of the
// no-backorder scenario (the 3-unit receipt and the over-delivery its wizard
// completed) are done and cannot be unlinked on either side. They stay behind,
// prefixed ZQ7, and are listed in the APP-STOCK-001 MATRIX evidence together
// with the archived product. The backorder transfers, the draft over-delivery
// and the no-stock confirmed delivery are unlinked on both sides.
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
		gProduct, oProduct             int64
		gReceipt, oReceipt             int64
		gNoStock, oNoStock             int64
		gDelivery, oDelivery           int64
		gOver, oOver                   int64
		gBackorder, oBackorder         int64
		gUnlink, oUnlink               int64
		gDraftPartial, oDraftPartial   int64
		gDraftFull, oDraftFull         int64
		gDraftEmpty, oDraftEmpty       int64
		gCancelReceipt, oCancelReceipt int64
		gCancelOver, oCancelOver       int64
		receiptDone, deliveryDone      bool
		overDone                       bool
		draftFullDone, draftEmptyDone  bool
		cancelReceiptDone              bool
		cancelOverDone                 bool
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
		if !overDone {
			if oOver != 0 {
				h.odooUnlinkModel(t, "stock.picking", oOver)
			}
			if gOver != 0 {
				h.godoDeleteModel(t, "stock.picking", gOver)
			}
		}
		if oBackorder != 0 {
			h.odooUnlinkModel(t, "stock.picking", oBackorder)
		}
		if gBackorder != 0 {
			h.godoDeleteModel(t, "stock.picking", gBackorder)
		}
		if oUnlink != 0 {
			h.odooUnlinkModel(t, "stock.picking", oUnlink)
		}
		if gUnlink != 0 {
			h.godoDeleteModel(t, "stock.picking", gUnlink)
		}
		if oDraftPartial != 0 {
			h.odooUnlinkModel(t, "stock.picking", oDraftPartial)
		}
		if gDraftPartial != 0 {
			h.godoDeleteModel(t, "stock.picking", gDraftPartial)
		}
		if !draftFullDone {
			if oDraftFull != 0 {
				h.odooUnlinkModel(t, "stock.picking", oDraftFull)
			}
			if gDraftFull != 0 {
				h.godoDeleteModel(t, "stock.picking", gDraftFull)
			}
		}
		if !draftEmptyDone {
			if oDraftEmpty != 0 {
				h.odooUnlinkModel(t, "stock.picking", oDraftEmpty)
			}
			if gDraftEmpty != 0 {
				h.godoDeleteModel(t, "stock.picking", gDraftEmpty)
			}
		}
		if !cancelReceiptDone {
			if oCancelReceipt != 0 {
				h.odooUnlinkModel(t, "stock.picking", oCancelReceipt)
			}
			if gCancelReceipt != 0 {
				h.godoDeleteModel(t, "stock.picking", gCancelReceipt)
			}
		}
		if !cancelOverDone {
			if oCancelOver != 0 {
				h.odooUnlinkModel(t, "stock.picking", oCancelOver)
			}
			if gCancelOver != 0 {
				h.godoDeleteModel(t, "stock.picking", gCancelOver)
			}
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	// Step 1: a product on both systems, both marked storable. godo's
	// product.product now declares is_storable, so the value is asserted
	// against the reference rather than recorded as a divergence.
	gProduct, gStorable := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	if gStorable != true {
		t.Fatalf("is_storable diverges: godo %v != reference true", gStorable)
	}
	t.Logf("equivalent: create storable product -> is_storable=true on both systems")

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

	// Step 2: a 7-unit receipt so the delivery has stock to reserve. The extra
	// two units cover the draft delivery validated in step 2c, keeping the
	// on-hand the later steps see at the 5 the receipt differential established.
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
	oReceipt = h.odooCreatePickingWithMove(t, inName, m2oIDOrZero(oInType["id"]), oInSrc, oInDst, oProduct, 7.0)
	gReceipt = h.godoCreatePickingWithMove(t, inName, m2oIDOrZero(gInType["id"]), gInSrc, gInDst, gProduct, 7.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gReceipt, oReceipt)
	h.runPickingMethod(t, "stock.picking", "button_validate", gReceipt, oReceipt)
	receiptDone = true
	h.compareReceiptState(t, "receipt button_validate", gReceipt, oReceipt, "done")
	h.compareMoveStates(t, "receipt button_validate", gReceipt, oReceipt, []string{"done"})
	h.compareOnHand(t, "receipt button_validate", gProduct, oProduct, 7.0)

	// Step 2b: button_validate of a draft transfer confirms it first and only
	// forces moves that still hold nothing. A draft delivery of 9 against the 7
	// on hand therefore reserves 7 and, because that reservation is non-zero,
	// reaches the backorder wizard rather than completing. The transfer is left
	// assigned with its reservation; it is not done, so both sides can unlink it,
	// releasing the 7.
	draftPartialName := fmt.Sprintf("%s/DRAFT-PART/%s", seedPrefix, suffix)
	oDraftPartial = h.odooCreatePickingWithMove(t, draftPartialName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 9.0)
	gDraftPartial = h.godoCreatePickingWithMove(t, draftPartialName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 9.0)
	h.compareReceiptState(t, "draft over-delivery create", gDraftPartial, oDraftPartial, "draft")
	h.compareMoveStates(t, "draft over-delivery create", gDraftPartial, oDraftPartial, []string{"draft"})
	h.compareButtonValidateBackorderAction(t, "draft over-delivery button_validate", gDraftPartial, oDraftPartial)
	h.compareReceiptState(t, "draft over-delivery button_validate", gDraftPartial, oDraftPartial, "assigned")
	h.compareMoveStates(t, "draft over-delivery button_validate", gDraftPartial, oDraftPartial, []string{"partially_available"})
	h.compareReserved(t, "draft over-delivery button_validate", gProduct, oProduct, 7.0)
	h.compareOnHand(t, "draft over-delivery button_validate", gProduct, oProduct, 7.0)
	if _, gClass, err := h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gDraftPartial}}, nil); err != nil || gClass != nil {
		t.Fatalf("godo unlink of the draft over-delivery: %v %+v", err, gClass)
	}
	gDraftPartial = 0
	if _, oClass, err := h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oDraftPartial}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference unlink of the draft over-delivery: %v %+v", err, oClass)
	}
	oDraftPartial = 0
	h.compareReserved(t, "draft over-delivery unlink", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "draft over-delivery unlink", gProduct, oProduct, 7.0)

	// Step 2c: a draft delivery of 2 against the 7 on hand confirms, fully
	// reserves and completes with button_validate, leaving 5. godo used to be
	// equivalent here only because it ignored drafts; the differential now pins
	// the confirm-first, reserve, then complete path.
	draftFullName := fmt.Sprintf("%s/DRAFT-FULL/%s", seedPrefix, suffix)
	oDraftFull = h.odooCreatePickingWithMove(t, draftFullName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 2.0)
	gDraftFull = h.godoCreatePickingWithMove(t, draftFullName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 2.0)
	h.compareReceiptState(t, "draft delivery create", gDraftFull, oDraftFull, "draft")
	h.compareMoveStates(t, "draft delivery create", gDraftFull, oDraftFull, []string{"draft"})
	h.runPickingMethod(t, "stock.picking", "button_validate", gDraftFull, oDraftFull)
	draftFullDone = true
	h.compareReceiptState(t, "draft delivery button_validate", gDraftFull, oDraftFull, "done")
	h.compareMoveStates(t, "draft delivery button_validate", gDraftFull, oDraftFull, []string{"done"})
	h.compareOnHand(t, "draft delivery button_validate", gProduct, oProduct, 5.0)
	h.compareReserved(t, "draft delivery button_validate", gProduct, oProduct, 0.0)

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

	// Step 6b: deleting a reserved delivery frees its reservation on both
	// systems. The reference cancels the moves before unlinking them; godo's
	// stock.picking unlink guard releases what the open moves hold.
	unlinkName := fmt.Sprintf("%s/UNLINK/%s", seedPrefix, suffix)
	oUnlink = h.odooCreatePickingWithMove(t, unlinkName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 1.0)
	gUnlink = h.godoCreatePickingWithMove(t, unlinkName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 1.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gUnlink, oUnlink)
	h.compareReserved(t, "reserved delivery action_confirm", gProduct, oProduct, 1.0)
	if _, class, err := h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gUnlink}}, nil); err != nil || class != nil {
		t.Fatalf("godo unlink of the reserved delivery: %v %+v", err, class)
	}
	gUnlink = 0
	if _, class, err := h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oUnlink}}, nil); err != nil || class != nil {
		t.Fatalf("reference unlink of the reserved delivery: %v %+v", err, class)
	}
	oUnlink = 0
	h.compareReserved(t, "reserved delivery unlink", gProduct, oProduct, 0.0)
	h.compareOnHand(t, "reserved delivery unlink", gProduct, oProduct, 2.0)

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

	// Step 8: validating an under-reserved delivery. Neither side completes the
	// transfer: button_validate returns the backorder wizard action and leaves
	// the pickings assigned with their reservation intact.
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
	gAction, ok := gResult.(map[string]interface{})
	if !ok {
		t.Fatalf("godo button_validate on the over-delivery returned %T (%v), want the backorder action mapping", gResult, gResult)
	}
	oAction, ok := oResult.(map[string]interface{})
	if !ok {
		t.Fatalf("reference button_validate on the over-delivery returned %T (%v), want the backorder action mapping", oResult, oResult)
	}
	if gAction["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("godo button_validate on the over-delivery opened %v, want stock.backorder.confirmation", gAction["res_model"])
	}
	if oAction["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("reference button_validate on the over-delivery opened %v, want stock.backorder.confirmation", oAction["res_model"])
	}
	t.Logf("equivalent: button_validate of a partly reserved delivery returns the %v action on both systems and leaves the transfer ready", oAction["res_model"])

	h.compareReceiptState(t, "over-delivery button_validate", gOver, oOver, "assigned")
	h.compareMoveStates(t, "over-delivery button_validate", gOver, oOver, []string{"partially_available"})
	h.compareOnHand(t, "over-delivery button_validate", gProduct, oProduct, 2.0)
	h.compareReserved(t, "over-delivery button_validate", gProduct, oProduct, 2.0)

	// Step 9: the wizard's "Create Backorder?" choice. Both systems model the
	// reference's pick_ids many2many, so a client creates the wizard with the
	// same payload on each: an Odoo command 4 linking the transfer, exactly the
	// default_pick_ids the button_validate action context carries. The reference
	// process validates again with skip_backorder; godo performs the split
	// directly. Both complete the transfer with the 2 reserved and leave a
	// confirmed backorder holding the remaining 8, so nothing is on hand. The
	// wizard records are transient; the backorder transfer is located through
	// its backorder_id link.
	gWizard := h.godoCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(gOver))
	oWizard := h.odooCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(oOver))
	h.compareWizardPickIDs(t, "process wizard", gWizard, oWizard, gOver, oOver)
	gProcessKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{gOver}}}
	oProcessKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{oOver}}}
	if _, gClass, err = h.godoExecuteKW(t, "stock.backorder.confirmation", "process", []interface{}{[]interface{}{gWizard}}, gProcessKwargs); err != nil || gClass != nil {
		t.Fatalf("godo backorder confirmation process failed: %v %+v", err, gClass)
	}
	if _, oClass, err = h.odooExecuteKW(t, "stock.backorder.confirmation", "process", []interface{}{[]interface{}{oWizard}}, oProcessKwargs); err != nil || oClass != nil {
		t.Fatalf("reference backorder confirmation process failed: %v %+v", err, oClass)
	}
	gBackorder = h.godoBackorderOf(t, gOver)
	oBackorder = h.odooBackorderOf(t, oOver)
	// Both systems number the backorder from the outgoing type's sequence.
	for side, id := range map[string]int64{"godo": gBackorder, "reference": oBackorder} {
		var name interface{}
		if side == "godo" {
			name = h.godoReadFields(t, "stock.picking", id, []interface{}{"name"})["name"]
		} else {
			name = h.odooReadFields(t, "stock.picking", id, []interface{}{"name"})["name"]
		}
		if s, _ := name.(string); !outgoingNamePattern.MatchString(s) {
			t.Errorf("%s backorder name = %v, want the outgoing sequence form WH/OUT/NNNNN", side, name)
		}
	}
	h.writeModelRPC(t, "godo", "stock.picking", gBackorder, map[string]interface{}{"name": overName + "-BACK"})
	// The reference names the backorder from its own outgoing sequence; rename it
	// so the leftover carries the ZQ7 prefix, as the return differential does.
	if _, oClass, err = h.odooExecuteKW(t, "stock.picking", "write",
		[]interface{}{[]interface{}{oBackorder}, map[string]interface{}{"name": overName + "-BACK"}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference rename of the backorder: %v %+v", err, oClass)
	}
	overDone = true
	h.compareReceiptState(t, "backorder process", gOver, oOver, "done")
	h.compareMoveStates(t, "backorder process", gOver, oOver, []string{"done"})
	h.compareOnHand(t, "backorder process", gProduct, oProduct, 0.0)
	h.compareReserved(t, "backorder process", gProduct, oProduct, 0.0)
	h.compareBackorder(t, gBackorder, oBackorder, gOver, oOver, 8.0)

	// Unlink the backorder before the next scenario: a pending confirmed move
	// still waiting at the stock location would auto-reserve the stock the
	// no-backorder receipt below brings in, so neither side would have anything
	// free for the over-delivery. The reference permits unlinking a confirmed
	// transfer, and godo's unlink guard cancels its open move.
	if _, oClass, err = h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oBackorder}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference unlink of the backorder: %v %+v", err, oClass)
	}
	oBackorder = 0
	if _, gClass, err = h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gBackorder}}, nil); err != nil || gClass != nil {
		t.Fatalf("godo unlink of the backorder: %v %+v", err, gClass)
	}
	gBackorder = 0

	// Step 9b: the wizard's "No Backorder" choice, next to the process step. A
	// 3-unit receipt restores stock; an over-delivery of 5 then reserves the 3
	// and button_validate returns the wizard action. The reference's
	// process_cancel_backorder validates with skip_backorder and lists the
	// wizard's pick_ids as not-to-backorder, so no backorder transfer appears
	// and the original move keeps its full 5 demand even though only the 3 it
	// reserved moved. godo must match; before this slice it exposed no
	// process_cancel_backorder at all (the divergence recorded in 26cc4f0).
	cancelReceiptName := fmt.Sprintf("%s/CANCEL-IN/%s", seedPrefix, suffix)
	oCancelReceipt = h.odooCreatePickingWithMove(t, cancelReceiptName, m2oIDOrZero(oInType["id"]), oInSrc, oInDst, oProduct, 3.0)
	gCancelReceipt = h.godoCreatePickingWithMove(t, cancelReceiptName, m2oIDOrZero(gInType["id"]), gInSrc, gInDst, gProduct, 3.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gCancelReceipt, oCancelReceipt)
	h.runPickingMethod(t, "stock.picking", "button_validate", gCancelReceipt, oCancelReceipt)
	cancelReceiptDone = true
	h.compareReceiptState(t, "no-backorder receipt button_validate", gCancelReceipt, oCancelReceipt, "done")
	h.compareMoveStates(t, "no-backorder receipt button_validate", gCancelReceipt, oCancelReceipt, []string{"done"})
	h.compareOnHand(t, "no-backorder receipt button_validate", gProduct, oProduct, 3.0)

	cancelOverName := fmt.Sprintf("%s/CANCEL-OVER/%s", seedPrefix, suffix)
	oCancelOver = h.odooCreatePickingWithMove(t, cancelOverName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 5.0)
	gCancelOver = h.godoCreatePickingWithMove(t, cancelOverName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 5.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gCancelOver, oCancelOver)
	h.compareReceiptState(t, "no-backorder over-delivery action_confirm", gCancelOver, oCancelOver, "assigned")
	h.compareMoveStates(t, "no-backorder over-delivery action_confirm", gCancelOver, oCancelOver, []string{"partially_available"})
	h.compareReserved(t, "no-backorder over-delivery action_confirm", gProduct, oProduct, 3.0)
	h.compareButtonValidateBackorderAction(t, "no-backorder over-delivery button_validate", gCancelOver, oCancelOver)
	h.compareReceiptState(t, "no-backorder over-delivery button_validate", gCancelOver, oCancelOver, "assigned")
	h.compareMoveStates(t, "no-backorder over-delivery button_validate", gCancelOver, oCancelOver, []string{"partially_available"})

	gCancelWizard := h.godoCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(gCancelOver))
	oCancelWizard := h.odooCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(oCancelOver))
	h.compareWizardPickIDs(t, "process_cancel_backorder wizard", gCancelWizard, oCancelWizard, gCancelOver, oCancelOver)
	gCancelKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{gCancelOver}}}
	oCancelKwargs := map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{oCancelOver}}}
	if _, gClass, err = h.godoExecuteKW(t, "stock.backorder.confirmation", "process_cancel_backorder", []interface{}{[]interface{}{gCancelWizard}}, gCancelKwargs); err != nil || gClass != nil {
		t.Fatalf("godo backorder confirmation process_cancel_backorder failed: %v %+v", err, gClass)
	}
	if _, oClass, err = h.odooExecuteKW(t, "stock.backorder.confirmation", "process_cancel_backorder", []interface{}{[]interface{}{oCancelWizard}}, oCancelKwargs); err != nil || oClass != nil {
		t.Fatalf("reference backorder confirmation process_cancel_backorder failed: %v %+v", err, oClass)
	}
	cancelOverDone = true
	h.compareReceiptState(t, "no-backorder process_cancel_backorder", gCancelOver, oCancelOver, "done")
	h.compareMoveStates(t, "no-backorder process_cancel_backorder", gCancelOver, oCancelOver, []string{"done"})
	h.compareOnHand(t, "no-backorder process_cancel_backorder", gProduct, oProduct, 0.0)
	h.compareReserved(t, "no-backorder process_cancel_backorder", gProduct, oProduct, 0.0)
	// Unlike process, the transfer's move keeps its full demand: the reference
	// does not split it into a backorder, it just records the 3 it moved.
	h.compareMoveDemandAndQuantity(t, "no-backorder process_cancel_backorder", gCancelOver, oCancelOver, 5.0, 3.0)
	h.compareNoBackorder(t, "no-backorder process_cancel_backorder", gCancelOver, oCancelOver)

	// Step 10: with everything consumed (on hand 0), a draft delivery of 3 still
	// validates: button_validate confirms it, finds nothing to reserve, forces the
	// move to its demand and completes, leaving the source quant at -3. A
	// confirmed transfer in the same state is refused in step 1b, so this pins
	// the draft half of the reference's button_validate.
	draftEmptyName := fmt.Sprintf("%s/DRAFT-EMPTY/%s", seedPrefix, suffix)
	oDraftEmpty = h.odooCreatePickingWithMove(t, draftEmptyName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gDraftEmpty = h.godoCreatePickingWithMove(t, draftEmptyName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	h.compareReceiptState(t, "draft no-stock delivery create", gDraftEmpty, oDraftEmpty, "draft")
	h.compareMoveStates(t, "draft no-stock delivery create", gDraftEmpty, oDraftEmpty, []string{"draft"})
	h.runPickingMethod(t, "stock.picking", "button_validate", gDraftEmpty, oDraftEmpty)
	draftEmptyDone = true
	h.compareReceiptState(t, "draft no-stock delivery button_validate", gDraftEmpty, oDraftEmpty, "done")
	h.compareMoveStates(t, "draft no-stock delivery button_validate", gDraftEmpty, oDraftEmpty, []string{"done"})
	h.compareOnHand(t, "draft no-stock delivery button_validate", gProduct, oProduct, -3.0)
	h.compareReserved(t, "draft no-stock delivery button_validate", gProduct, oProduct, 0.0)

	t.Logf("ZQ7 leftovers in the pinned reference: done receipt %d (%s), done delivery %d (%s), done over-delivery %d (%s), "+
		"done draft deliveries %d (%s) and %d (%s), done no-backorder receipt %d (%s) and done no-backorder over-delivery %d (%s), "+
		"archived product %d (%s); the backorder (%s-BACK), the no-stock delivery %s and the draft over-delivery %s were unlinked. "+
		"All recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence",
		oReceipt, inName, oDelivery, outName, oOver, overName,
		oDraftFull, draftFullName, oDraftEmpty, draftEmptyName,
		oCancelReceipt, cancelReceiptName, oCancelOver, cancelOverName, oProduct, name,
		overName, noStockName, draftPartialName)
}

// compareBackorder asserts both systems left a confirmed, not-yet-reserved
// backorder for the remainder of the original transfer, linked to it through
// backorder_id, and that its move carries wantDemand with nothing done.
func (h *diffHarness) compareBackorder(t *testing.T, gBackorder, oBackorder, gOrig, oOrig int64, wantDemand float64) {
	t.Helper()
	gPicking := h.godoReadFields(t, "stock.picking", gBackorder, []interface{}{"state", "backorder_id"})
	oPicking := h.odooReadFields(t, "stock.picking", oBackorder, []interface{}{"state"})
	oBackorderLink := h.odooReadFields(t, "stock.picking", oBackorder, []interface{}{"backorder_id"})
	if state, _ := oPicking["state"].(string); state != "confirmed" {
		t.Fatalf("reference backorder state = %q, want confirmed", state)
	}
	if state, _ := gPicking["state"].(string); state != "confirmed" {
		t.Fatalf("godo backorder state = %q, want confirmed", state)
	}
	if got := m2oIDOrZero(gPicking["backorder_id"]); got != gOrig {
		t.Fatalf("godo backorder backorder_id = %d, want the original transfer %d", got, gOrig)
	}
	if got := m2oIDOrZero(oBackorderLink["backorder_id"]); got != oOrig {
		t.Fatalf("reference backorder backorder_id = %d, want the original transfer %d", got, oOrig)
	}

	gMoves := h.godoSearchRecords(t, "stock.move",
		[]interface{}{[]interface{}{"picking_id", "=", gBackorder}},
		[]interface{}{"product_uom_qty", "quantity"}, 10, "id asc")
	oMoves := h.odooSearchMoves(t, oBackorder, []interface{}{"product_uom_qty", "quantity"})
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("backorder move count diverges: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	gDemand, _ := numericFrom(gMoves[0]["product_uom_qty"])
	oDemand, _ := numericFrom(oMoves[0]["product_uom_qty"])
	gQuantity, _ := numericFrom(gMoves[0]["quantity"])
	oQuantity, _ := numericFrom(oMoves[0]["quantity"])
	if oDemand != wantDemand {
		t.Fatalf("reference backorder demand = %v, want %v", oDemand, wantDemand)
	}
	if gDemand != oDemand || gQuantity != oQuantity {
		t.Fatalf("backorder move diverges: godo demand/quantity %v/%v != reference %v/%v", gDemand, gQuantity, oDemand, oQuantity)
	}
	t.Logf("equivalent: backorder after process -> confirmed, linked to the original, move demand %v done %v on both systems", gDemand, gQuantity)
}

// compareMoveDemandAndQuantity asserts the single move of a transfer keeps
// wantDemand and records wantQuantity on both systems. The "No Backorder"
// choice uses it to pin that, unlike process, the original move is not split:
// its demand stays at the ordered quantity while its done quantity is only what
// was reserved.
func (h *diffHarness) compareMoveDemandAndQuantity(t *testing.T, step string, gPicking, oPicking int64, wantDemand, wantQuantity float64) {
	t.Helper()
	gMoves := h.godoSearchRecords(t, "stock.move",
		[]interface{}{[]interface{}{"picking_id", "=", gPicking}},
		[]interface{}{"product_uom_qty", "quantity"}, 10, "id asc")
	oMoves := h.odooSearchMoves(t, oPicking, []interface{}{"product_uom_qty", "quantity"})
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("%s move count diverges: godo %d, reference %d, want 1 each", step, len(gMoves), len(oMoves))
	}
	gDemand, _ := numericFrom(gMoves[0]["product_uom_qty"])
	oDemand, _ := numericFrom(oMoves[0]["product_uom_qty"])
	gQuantity, _ := numericFrom(gMoves[0]["quantity"])
	oQuantity, _ := numericFrom(oMoves[0]["quantity"])
	if oDemand != wantDemand || oQuantity != wantQuantity {
		t.Fatalf("reference %s move demand/quantity = %v/%v, want %v/%v", step, oDemand, oQuantity, wantDemand, wantQuantity)
	}
	if gDemand != oDemand || gQuantity != oQuantity {
		t.Fatalf("%s move diverges: godo demand/quantity %v/%v != reference %v/%v", step, gDemand, gQuantity, oDemand, oQuantity)
	}
	t.Logf("equivalent: %s leaves move demand %v done %v on both systems", step, gDemand, gQuantity)
}

// compareNoBackorder asserts neither system linked a backorder transfer to
// orig through backorder_id, the difference between the wizard's "No Backorder"
// choice and process.
func (h *diffHarness) compareNoBackorder(t *testing.T, step string, gOrig, oOrig int64) {
	t.Helper()
	gRows := h.godoSearchRecords(t, "stock.picking",
		[]interface{}{[]interface{}{"backorder_id", "=", gOrig}},
		[]interface{}{"id"}, 10, "id asc")
	if len(gRows) != 0 {
		t.Fatalf("godo %s created %d backorder(s) for transfer %d, want none", step, len(gRows), gOrig)
	}
	var oRows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.picking", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"backorder_id", "=", oOrig}}},
		map[string]interface{}{"fields": []interface{}{"id"}, "limit": 10}, &oRows); err != nil {
		t.Fatalf("reference backorder search for %s failed: %v", step, err)
	}
	if len(oRows) != 0 {
		t.Fatalf("reference %s created %d backorder(s) for transfer %d, want none", step, len(oRows), oOrig)
	}
	t.Logf("equivalent: %s creates no backorder on either system", step)
}

// godoBackorderOf finds the single backorder transfer godo linked to orig via
// backorder_id.
func (h *diffHarness) godoBackorderOf(t *testing.T, orig int64) int64 {
	t.Helper()
	records := h.godoSearchRecords(t, "stock.picking",
		[]interface{}{[]interface{}{"backorder_id", "=", orig}},
		[]interface{}{"id", "state", "backorder_id"}, 10, "id asc")
	if len(records) != 1 {
		t.Fatalf("godo backorder search for original %d returned %d rows, want 1", orig, len(records))
	}
	return asInt64(records[0]["id"])
}

// odooBackorderOf finds the single backorder transfer the reference linked to
// orig via backorder_id.
func (h *diffHarness) odooBackorderOf(t *testing.T, orig int64) int64 {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.picking", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"backorder_id", "=", orig}}},
		map[string]interface{}{"fields": []interface{}{"id"}, "limit": 10}, &rows); err != nil {
		t.Fatalf("reference backorder search for original %d failed: %v", orig, err)
	}
	if len(rows) != 1 {
		t.Fatalf("reference backorder search for original %d returned %d rows, want 1", orig, len(rows))
	}
	return asInt64(rows[0]["id"])
}

// odooSearchMoves reads a reference picking's moves.
func (h *diffHarness) odooSearchMoves(t *testing.T, pickingID int64, fields []interface{}) []map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"picking_id", "=", pickingID}}},
		map[string]interface{}{"fields": fields, "limit": 10}, &rows); err != nil {
		t.Fatalf("reference search_read stock.move for picking %d failed: %v", pickingID, err)
	}
	return rows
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

// compareButtonValidateBackorderAction asserts button_validate of a transfer
// that reserved only part of its demand returns the stock.backorder.confirmation
// action on both systems rather than completing, leaving the transfer ready.
// It is the draft counterpart of the over-delivery check step 8 performs after
// an explicit action_confirm.
func (h *diffHarness) compareButtonValidateBackorderAction(t *testing.T, step string, gID, oID int64) {
	t.Helper()
	gResult, gClass, err := h.godoExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{gID}}, nil)
	if err != nil {
		t.Fatalf("godo button_validate transport failure on %s: %v", step, err)
	}
	if gClass != nil {
		t.Fatalf("godo button_validate on %s failed: %s: %s", step, gClass.Name, gClass.Message)
	}
	oResult, oClass, err := h.odooExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{oID}}, nil)
	if err != nil {
		t.Fatalf("reference button_validate transport failure on %s: %v", step, err)
	}
	if oClass != nil {
		t.Fatalf("reference button_validate on %s failed: %s: %s", step, oClass.Name, oClass.Message)
	}
	gAction, ok := gResult.(map[string]interface{})
	if !ok {
		t.Fatalf("godo button_validate on %s returned %T (%v), want the backorder action mapping", step, gResult, gResult)
	}
	oAction, ok := oResult.(map[string]interface{})
	if !ok {
		t.Fatalf("reference button_validate on %s returned %T (%v), want the backorder action mapping", step, oResult, oResult)
	}
	if gAction["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("godo button_validate on %s opened %v, want stock.backorder.confirmation", step, gAction["res_model"])
	}
	if oAction["res_model"] != "stock.backorder.confirmation" {
		t.Fatalf("reference button_validate on %s opened %v, want stock.backorder.confirmation", step, oAction["res_model"])
	}
	gDefault := wizardDefaultPickIDs(gAction["context"])
	oDefault := wizardDefaultPickIDs(oAction["context"])
	if len(gDefault) != 1 || gDefault[0] != gID {
		t.Fatalf("godo button_validate on %s action context default_pick_ids = %v, want [%d]", step, gDefault, gID)
	}
	if len(oDefault) != 1 || oDefault[0] != oID {
		t.Fatalf("reference button_validate on %s action context default_pick_ids = %v, want [%d]", step, oDefault, oID)
	}
	t.Logf("equivalent: button_validate of a draft transfer that reserved only part of its demand returns the %v action with default_pick_ids [[4, %d]] on both systems", oAction["res_model"], oID)
}

// wizardDefaultPickIDs reads the Odoo command-4 ids from an action context's
// default_pick_ids, the payload the button_validate action seeds the backorder
// wizard with ([(4, p.id) for p in self] on the reference).
func wizardDefaultPickIDs(context interface{}) []int64 {
	ctx, ok := context.(map[string]interface{})
	if !ok {
		return nil
	}
	items, ok := ctx["default_pick_ids"].([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		command, ok := item.([]interface{})
		if !ok || len(command) < 2 {
			continue
		}
		op, ok := numericID(command[0])
		if !ok || op != 4 {
			continue
		}
		if id, ok := numericID(command[1]); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// backorderWizardValues is the payload a client that follows button_validate's
// action writes to open the stock.backorder.confirmation wizard: its
// default_pick_ids [(4, id)] links the transfer through the pick_ids
// many2many, which both systems model now; godo used a picking_id many2one
// until APP-STOCK-001d. Keeping the shape in one helper means every stock
// differential creates the wizard the same way.
func backorderWizardValues(pickingID int64) map[string]interface{} {
	return map[string]interface{}{
		"pick_ids": []interface{}{[]interface{}{4, pickingID}},
	}
}

// compareWizardPickIDs asserts the backorder wizard links its transfer through
// the pick_ids many2many on both systems -- the relation a client receives in
// the record and writes back from the action context.
func (h *diffHarness) compareWizardPickIDs(t *testing.T, step string, gWizard, oWizard, gPicking, oPicking int64) {
	t.Helper()
	gValue := h.godoReadFields(t, "stock.backorder.confirmation", gWizard, []interface{}{"pick_ids"})["pick_ids"]
	oValue := h.odooReadFields(t, "stock.backorder.confirmation", oWizard, []interface{}{"pick_ids"})["pick_ids"]
	gIDs := m2mIDs(gValue)
	oIDs := m2mIDs(oValue)
	if len(gIDs) != 1 || gIDs[0] != gPicking {
		t.Fatalf("godo %s wizard pick_ids = %v, want [%d]", step, gIDs, gPicking)
	}
	if len(oIDs) != 1 || oIDs[0] != oPicking {
		t.Fatalf("reference %s wizard pick_ids = %v, want [%d]", step, oIDs, oPicking)
	}
	t.Logf("equivalent: %s wizard pick_ids links its transfer on both systems", step)
}

// m2mIDs normalises a many2many field value read over JSON-RPC into record ids.
// The decoder yields json.Number; the integer and float forms are accepted too.
func m2mIDs(value interface{}) []int64 {
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if id, ok := numericID(item); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// numericID reads an integer from the JSON decoder's numeric shapes.
func numericID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		id, err := v.Int64()
		return id, err == nil
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	default:
		return 0, false
	}
}
