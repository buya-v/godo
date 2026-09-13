package compatdiff

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Differential check for APP-STOCK-001: the return slice, the fourth leg of the
// receipt/reserve/deliver/return acceptance criterion.
//
// Reference behavior probed live on the pinned godo_ref_apps before writing
// this test:
//
//   - a stock.return.picking wizard created for a done outgoing delivery gets
//     one product_return_moves line per returnable move, quantity 0
//   - action_create_returns builds and assigns a new incoming transfer:
//     source = the delivery's destination (the customer location),
//     destination = the incoming type's default destination (stock),
//     origin = "Return of <delivery name>", return_id = the delivery, one move
//     per non-zero line with state assigned and origin_returned_move_id = the
//     original move
//   - the return is validated, which moves the goods back and restores on-hand
//     to its pre-delivery level
//
// action_create_returns returns an ir.actions.act_window that opens the new
// transfer: name "Returned Picking", type "ir.actions.act_window", res_model
// "stock.picking", view_mode "form", res_id the new transfer, and context
// self.env.context (the call context, empty when none is passed). godo returns
// the same mapping; only res_id differs because each system numbered its own
// return. compareReturnAction probes both live actions and asserts that.
//
// godo must reproduce that end state. The return type is compared by code, the
// locations structurally (each side must leave from its own delivery's
// destination and arrive at its own stock), and origin by prefix plus the
// delivery's own name; picking names come from different sequences and are not
// part of the comparison.
//
// Cleanup note: the receipt, the delivery and the return are all done and
// cannot be unlinked on either side, so they stay behind, prefixed ZQ7, and are
// listed in the APP-STOCK-001 MATRIX evidence together with the archived
// product. godo's wizard is deleted; the reference's is a TransientModel whose
// access rules forbid unlink, so it is left for Odoo's autovacuum, which
// reclaims transient rows after their max age.
func TestStockReturnDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping stock return differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
		t.Skipf("godo at %s does not expose stock.picking; skipping return differential", godoURL)
	}
	if !h.godoHasModel(t, "stock.return.picking") {
		t.Skipf("godo at %s does not expose stock.return.picking; skipping return differential", godoURL)
	}
	if err := h.odoo.ExecuteKW(ctx, "stock.return.picking", "fields_get",
		[]interface{}{[]interface{}{"picking_id"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no stock.return.picking model (%v); "+
			"skipping return differential", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("%s-Stock-Return-%s", seedPrefix, suffix)
	inName := fmt.Sprintf("%s/IN/%s", seedPrefix, suffix)
	outName := fmt.Sprintf("%s/OUT/%s", seedPrefix, suffix)

	var (
		gProduct, oProduct        int64
		gReceipt, oReceipt        int64
		gDelivery, oDelivery      int64
		gWizard, oWizard          int64
		gReturn, oReturn          int64
		gCustomer, oCustomer      int64
		receiptDone, deliveryDone bool
		returnValidated           bool
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// godo's wizard is an ordinary row and is deleted; done transfers cannot
		// be. The reference wizard is a TransientModel whose ACL denies unlink,
		// so it is deliberately left to Odoo's autovacuum rather than logging a
		// cleanup failure on every run.
		if gWizard != 0 {
			h.godoDeleteModel(t, "stock.return.picking", gWizard)
		}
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
		if !returnValidated {
			if oReturn != 0 {
				h.odooUnlinkModel(t, "stock.picking", oReturn)
			}
			if gReturn != 0 {
				h.godoDeleteModel(t, "stock.picking", gReturn)
			}
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		// Done transfers keep referencing the customers, so they are archived.
		if oCustomer != 0 {
			h.odooArchiveModel(t, "res.partner", oCustomer)
		}
		if gCustomer != 0 {
			h.godoArchiveModel(t, "res.partner", gCustomer)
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

	// Resolve the operation types and their default locations once.
	oInType := h.odooPickingType(t, "incoming")
	oInSrc := m2oIDOrZero(oInType["default_location_src_id"])
	oInDst := m2oIDOrZero(oInType["default_location_dest_id"])
	oOutType := h.odooPickingType(t, "outgoing")
	oOutSrc := m2oIDOrZero(oOutType["default_location_src_id"])
	oOutDst := m2oIDOrZero(oOutType["default_location_dest_id"])

	gInType := h.godoPickingType(t, "incoming")
	gInDst := m2oIDOrZero(gInType["default_location_dest_id"])
	if gInDst == 0 {
		gInDst = h.godoLocationByUsage(t, "internal")
	}
	gOutType := h.godoPickingType(t, "outgoing")
	gOutSrc := m2oIDOrZero(gOutType["default_location_src_id"])
	if gOutSrc == 0 {
		gOutSrc = h.godoLocationByUsage(t, "internal")
	}
	gOutDst := m2oIDOrZero(gOutType["default_location_dest_id"])
	if gOutDst == 0 {
		gOutDst = h.godoLocationByUsage(t, "customer")
	}
	if oInSrc == 0 || oInDst == 0 || oOutSrc == 0 || oOutDst == 0 || gInDst == 0 || gOutSrc == 0 || gOutDst == 0 {
		t.Fatalf("could not resolve operation types: odoo in(%d->%d) out(%d->%d) godo in(->%d) out(%d->%d)",
			oInSrc, oInDst, oOutSrc, oOutDst, gInDst, gOutSrc, gOutDst)
	}

	// Step 2: receive 5 so the delivery has stock.
	oReceipt = h.odooCreatePickingWithMove(t, inName, m2oIDOrZero(oInType["id"]), oInSrc, oInDst, oProduct, 5.0)
	gReceipt = h.godoCreatePickingWithMove(t, inName, m2oIDOrZero(gInType["id"]), h.godoLocationByUsage(t, "supplier"), gInDst, gProduct, 5.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gReceipt, oReceipt)
	h.runPickingMethod(t, "stock.picking", "button_validate", gReceipt, oReceipt)
	receiptDone = true
	h.compareReceiptState(t, "receipt button_validate", gReceipt, oReceipt, "done")
	h.compareOnHand(t, "receipt button_validate", gProduct, oProduct, 5.0)

	// Step 3: deliver 3 and validate, leaving 2 on hand.
	oDelivery = h.odooCreatePickingWithMove(t, outName, m2oIDOrZero(oOutType["id"]), oOutSrc, oOutDst, oProduct, 3.0)
	gDelivery = h.godoCreatePickingWithMove(t, outName, m2oIDOrZero(gOutType["id"]), gOutSrc, gOutDst, gProduct, 3.0)
	// The delivery goes to a customer so the return's partner can be compared:
	// the reference builds the return by copying the delivery, partner included.
	gCustomer = h.godoCreate(t, map[string]interface{}{"name": name + "-Customer"})
	oCustomer = h.odooCreate(t, map[string]interface{}{"name": name + "-Customer"})
	h.writeModelRPC(t, "godo", "stock.picking", gDelivery, map[string]interface{}{"partner_id": gCustomer})
	h.writeModelRPC(t, "reference", "stock.picking", oDelivery, map[string]interface{}{"partner_id": oCustomer})
	h.runPickingMethod(t, "stock.picking", "action_confirm", gDelivery, oDelivery)
	h.runPickingMethod(t, "stock.picking", "button_validate", gDelivery, oDelivery)
	deliveryDone = true
	h.compareReceiptState(t, "delivery button_validate", gDelivery, oDelivery, "done")
	h.compareMoveStates(t, "delivery button_validate", gDelivery, oDelivery, []string{"done"})
	h.compareOnHand(t, "delivery button_validate", gProduct, oProduct, 2.0)
	h.compareReserved(t, "delivery button_validate", gProduct, oProduct, 0.0)

	// Step 4: open the return wizard for the done delivery. Both sides fill one
	// line for the single returnable move, with quantity 0.
	gWizard = h.godoCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": gDelivery})
	oWizard = h.odooCreateModel(t, "stock.return.picking", map[string]interface{}{"picking_id": oDelivery})

	gLines := h.returnWizardLineIDs(t, true, gWizard)
	oLines := h.returnWizardLineIDs(t, false, oWizard)
	if len(oLines) != 1 {
		t.Fatalf("reference return wizard has %d lines, want 1", len(oLines))
	}
	if len(gLines) != 1 {
		t.Fatalf("godo return wizard has %d lines, want 1", len(gLines))
	}
	if q := h.returnLineQuantity(t, false, oLines[0]); q != 0.0 {
		t.Fatalf("reference return line default quantity = %v, want 0", q)
	}
	if q := h.returnLineQuantity(t, true, gLines[0]); q != 0.0 {
		t.Fatalf("godo return line default quantity = %v, want 0", q)
	}
	t.Logf("equivalent: wizard create -> one product_return_moves line, quantity 0 on both systems")

	// Step 5: ask for the full 3 units back.
	h.writeReturnLineQuantity(t, true, gLines[0], 3.0)
	h.writeReturnLineQuantity(t, false, oLines[0], 3.0)
	if q := h.returnLineQuantity(t, false, oLines[0]); q != 3.0 {
		t.Fatalf("reference return line quantity after write = %v, want 3", q)
	}
	if q := h.returnLineQuantity(t, true, gLines[0]); q != 3.0 {
		t.Fatalf("godo return line quantity after write = %v, want 3", q)
	}

	// Step 6: action_create_returns builds and assigns the return transfer.
	gResult, gClass, err := h.godoExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{gWizard}}, nil)
	if err != nil {
		t.Fatalf("godo action_create_returns transport failure: %v", err)
	}
	if gClass != nil {
		t.Fatalf("godo action_create_returns failed: %s: %s", gClass.Name, gClass.Message)
	}
	gAction, ok := gResult.(map[string]interface{})
	if !ok {
		t.Fatalf("godo action_create_returns returned %T (%v), want the return action mapping", gResult, gResult)
	}
	gReturn = asInt64(gAction["res_id"])
	if gReturn == 0 {
		t.Fatalf("godo action_create_returns returned no res_id: %v", gAction)
	}
	oResult, oClass, err := h.odooExecuteKW(t, "stock.return.picking", "action_create_returns",
		[]interface{}{[]interface{}{oWizard}}, nil)
	if err != nil {
		t.Fatalf("reference action_create_returns transport failure: %v", err)
	}
	if oClass != nil {
		t.Fatalf("reference action_create_returns failed: %s: %s", oClass.Name, oClass.Message)
	}
	oAction, ok := oResult.(map[string]interface{})
	if !ok {
		t.Fatalf("reference action_create_returns returned %T (%v), want the return action mapping", oResult, oResult)
	}
	oReturn = asInt64(oAction["res_id"])
	if oReturn == 0 {
		t.Fatalf("reference action_create_returns returned no res_id: %v", oAction)
	}
	h.compareReturnAction(t, gAction, oAction, gReturn, oReturn)
	// Both systems number the return from the incoming type's sequence.
	incomingNamePattern := regexp.MustCompile(`^WH/IN/\d{5}$`)
	gReturnName, _ := h.godoReadFields(t, "stock.picking", gReturn, []interface{}{"name"})["name"].(string)
	oReturnName, _ := h.odooReadFields(t, "stock.picking", oReturn, []interface{}{"name"})["name"].(string)
	if !incomingNamePattern.MatchString(gReturnName) || !incomingNamePattern.MatchString(oReturnName) {
		t.Fatalf("return names: godo %q, reference %q, want the incoming sequence form WH/IN/NNNNN on both", gReturnName, oReturnName)
	}
	h.writeModelRPC(t, "godo", "stock.picking", gReturn, map[string]interface{}{"name": outName + "-RET"})

	// Odoo's action names the new transfer from its WH/IN sequence, which would
	// not carry the ZQ7 prefix this suite must leave on every record it creates
	// in the shared reference. Rename it to the <delivery>-RET form godo
	// produces so the unavoidable done-transfer leftover is identifiable.
	// Names are not compared: the two systems use independent sequences.
	if _, class, err := h.odooExecuteKW(t, "stock.picking", "write",
		[]interface{}{[]interface{}{oReturn}, map[string]interface{}{"name": outName + "-RET"}}, nil); err != nil {
		t.Fatalf("reference return rename transport failure: %v", err)
	} else if class != nil {
		t.Fatalf("reference return rename failed: %s: %s", class.Name, class.Message)
	}

	// Step 7: the created transfer is a ready incoming return linked to the
	// delivery, leaving the customer location for stock.
	gReturnFields := h.godoReadFields(t, "stock.picking", gReturn,
		[]interface{}{"name", "origin", "state", "picking_type_id", "location_id", "location_dest_id", "return_id", "partner_id"})
	oReturnFields := h.odooReadFields(t, "stock.picking", oReturn,
		[]interface{}{"name", "origin", "state", "picking_type_id", "location_id", "location_dest_id", "return_id", "partner_id"})

	h.compareReceiptState(t, "return action_create_returns", gReturn, oReturn, "assigned")
	h.compareMoveStates(t, "return action_create_returns", gReturn, oReturn, []string{"assigned"})

	if got, want := m2oIDOrZero(gReturnFields["picking_type_id"]), m2oIDOrZero(gInType["id"]); got != want {
		t.Fatalf("godo return type = %d, want its incoming type %d", got, want)
	}
	if got, want := m2oIDOrZero(oReturnFields["picking_type_id"]), m2oIDOrZero(oInType["id"]); got != want {
		t.Fatalf("reference return type = %d, want its incoming type %d", got, want)
	}
	if got, want := m2oIDOrZero(gReturnFields["location_id"]), gOutDst; got != want {
		t.Fatalf("godo return source = %d, want the delivery destination %d", got, want)
	}
	if got, want := m2oIDOrZero(gReturnFields["location_dest_id"]), gInDst; got != want {
		t.Fatalf("godo return destination = %d, want stock %d", got, want)
	}
	if got, want := m2oIDOrZero(oReturnFields["location_id"]), oOutDst; got != want {
		t.Fatalf("reference return source = %d, want the delivery destination %d", got, want)
	}
	if got, want := m2oIDOrZero(oReturnFields["location_dest_id"]), oInDst; got != want {
		t.Fatalf("reference return destination = %d, want stock %d", got, want)
	}
	if got := m2oIDOrZero(gReturnFields["return_id"]); got != gDelivery {
		t.Fatalf("godo return return_id = %d, want the delivery %d", got, gDelivery)
	}
	if got := m2oIDOrZero(oReturnFields["return_id"]); got != oDelivery {
		t.Fatalf("reference return return_id = %d, want the delivery %d", got, oDelivery)
	}
	if got := m2oIDOrZero(oReturnFields["partner_id"]); got != oCustomer {
		t.Fatalf("reference return partner = %d, want the delivery's customer %d", got, oCustomer)
	}
	if got := m2oIDOrZero(gReturnFields["partner_id"]); got != gCustomer {
		t.Fatalf("godo return partner = %d, want the delivery's customer %d (the reference copies it)", got, gCustomer)
	}

	gDeliveryName, _ := h.godoReadFields(t, "stock.picking", gDelivery, []interface{}{"name"})["name"].(string)
	oDeliveryName, _ := h.odooReadFields(t, "stock.picking", oDelivery, []interface{}{"name"})["name"].(string)
	gOrigin, _ := gReturnFields["origin"].(string)
	oOrigin, _ := oReturnFields["origin"].(string)
	if want := "Return of " + gDeliveryName; gOrigin != want {
		t.Fatalf("godo return origin = %q, want %q", gOrigin, want)
	}
	if want := "Return of " + oDeliveryName; oOrigin != want {
		t.Fatalf("reference return origin = %q, want %q", oOrigin, want)
	}
	if !strings.HasPrefix(gOrigin, "Return of ") || !strings.HasPrefix(oOrigin, "Return of ") {
		t.Fatalf("return origin prefix diverges: godo %q reference %q", gOrigin, oOrigin)
	}
	t.Logf("equivalent: return action_create_returns -> incoming transfer, customer -> stock, origin %q on both systems", "Return of <delivery>")

	// Step 7b: each return move reverses the delivery's move.
	gDeliveryMove, _ := h.singleMoveLink(t, true, gDelivery)
	oDeliveryMove, _ := h.singleMoveLink(t, false, oDelivery)
	_, gReturned := h.singleMoveLink(t, true, gReturn)
	_, oReturned := h.singleMoveLink(t, false, oReturn)
	if gReturned != gDeliveryMove {
		t.Fatalf("godo return move origin_returned_move_id = %d, want the delivery move %d", gReturned, gDeliveryMove)
	}
	if oReturned != oDeliveryMove {
		t.Fatalf("reference return move origin_returned_move_id = %d, want the delivery move %d", oReturned, oDeliveryMove)
	}

	// Step 8: the freshly confirmed return has not moved anything yet.
	h.compareOnHand(t, "return action_create_returns", gProduct, oProduct, 2.0)
	h.compareReserved(t, "return action_create_returns", gProduct, oProduct, 0.0)

	// Step 9: validate the return; the goods are back and on-hand is restored.
	h.runPickingMethod(t, "stock.picking", "button_validate", gReturn, oReturn)
	returnValidated = true
	h.compareReceiptState(t, "return button_validate", gReturn, oReturn, "done")
	h.compareMoveStates(t, "return button_validate", gReturn, oReturn, []string{"done"})
	h.compareOnHand(t, "return button_validate", gProduct, oProduct, 5.0)
	h.compareReserved(t, "return button_validate", gProduct, oProduct, 0.0)

	t.Logf("ZQ7 leftovers in the pinned reference: done receipt %d (%s), done delivery %d (%s), done return %d (%s) and archived product %d (%s); "+
		"all recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence",
		oReceipt, inName, oDelivery, outName, oReturn, outName+"-RET", oProduct, name)
}

// compareReturnAction pins the act_window stock.return.picking.
// action_create_returns builds: the reference's literal name/type/res_model/
// view_mode, its own new transfer in res_id, and the call context echoed back
// (empty here, because the differential passes none). The reference is checked
// against those literal values first, so a change on the reference side fails
// the test instead of silently redefining the contract godo has to match.
func (h *diffHarness) compareReturnAction(t *testing.T, godoAction, odooAction map[string]interface{}, godoReturn, odooReturn int64) {
	t.Helper()
	for field, value := range map[string]interface{}{
		"name":      "Returned Picking",
		"type":      "ir.actions.act_window",
		"res_model": "stock.picking",
		"view_mode": "form",
	} {
		if odooAction[field] != value {
			t.Fatalf("reference action_create_returns %s = %v, want %v", field, odooAction[field], value)
		}
		if godoAction[field] != value {
			t.Fatalf("godo action_create_returns %s = %v, want the reference's %v", field, godoAction[field], value)
		}
	}
	if got := asInt64(odooAction["res_id"]); got != odooReturn {
		t.Fatalf("reference action_create_returns res_id = %d, want its new transfer %d", got, odooReturn)
	}
	if got := asInt64(godoAction["res_id"]); got != godoReturn {
		t.Fatalf("godo action_create_returns res_id = %d, want its new transfer %d", got, godoReturn)
	}
	godoContext, godoOK := godoAction["context"].(map[string]interface{})
	odooContext, odooOK := odooAction["context"].(map[string]interface{})
	if !godoOK || !odooOK {
		t.Fatalf("action_create_returns context: godo %v (%T), reference %v (%T), want mappings on both",
			godoAction["context"], godoAction["context"], odooAction["context"], odooAction["context"])
	}
	if len(godoContext) != 0 || len(odooContext) != 0 {
		t.Fatalf("action_create_returns context with no call context: godo %v, reference %v, want empty on both", godoContext, odooContext)
	}
	t.Logf("equivalent: action_create_returns -> ir.actions.act_window name=%q view_mode=%q res_model=%q, context %v echoed on both systems",
		"Returned Picking", "form", "stock.picking", odooContext)
}

// returnWizardLineIDs reads the product_return_moves ids of a return wizard.
func (h *diffHarness) returnWizardLineIDs(t *testing.T, godo bool, wizardID int64) []int64 {
	t.Helper()
	var raw interface{}
	if godo {
		raw = h.godoReadFields(t, "stock.return.picking", wizardID, []interface{}{"product_return_moves"})["product_return_moves"]
	} else {
		raw = h.odooReadFields(t, "stock.return.picking", wizardID, []interface{}{"product_return_moves"})["product_return_moves"]
	}
	values, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		// The reference reads the one2many as bare ids; godo's REST reader
		// inlines each related record, so unwrap its id.
		if record, isRecord := value.(map[string]interface{}); isRecord {
			ids = append(ids, asInt64(record["id"]))
			continue
		}
		ids = append(ids, asInt64(value))
	}
	return ids
}

// returnLineQuantity reads one return line's quantity.
func (h *diffHarness) returnLineQuantity(t *testing.T, godo bool, lineID int64) float64 {
	t.Helper()
	var raw interface{}
	if godo {
		raw = h.godoReadFields(t, "stock.return.picking.line", lineID, []interface{}{"quantity"})["quantity"]
	} else {
		raw = h.odooReadFields(t, "stock.return.picking.line", lineID, []interface{}{"quantity"})["quantity"]
	}
	quantity, ok := numericFrom(raw)
	if !ok {
		t.Fatalf("return line %d quantity is %T (%v), want a number", lineID, raw, raw)
	}
	return quantity
}

// writeReturnLineQuantity sets a return line's quantity on one side.
func (h *diffHarness) writeReturnLineQuantity(t *testing.T, godo bool, lineID int64, quantity float64) {
	t.Helper()
	args := []interface{}{[]interface{}{lineID}, map[string]interface{}{"quantity": quantity}}
	if godo {
		_, class, err := h.godoExecuteKW(t, "stock.return.picking.line", "write", args, nil)
		if err != nil {
			t.Fatalf("godo return line write transport failure: %v", err)
		}
		if class != nil {
			t.Fatalf("godo return line write failed: %s: %s", class.Name, class.Message)
		}
		return
	}
	_, class, err := h.odooExecuteKW(t, "stock.return.picking.line", "write", args, nil)
	if err != nil {
		t.Fatalf("reference return line write transport failure: %v", err)
	}
	if class != nil {
		t.Fatalf("reference return line write failed: %s: %s", class.Name, class.Message)
	}
}

// singleMoveLink returns the id of a transfer's single move and the move it
// reverses (0 when it reverses nothing).
func (h *diffHarness) singleMoveLink(t *testing.T, godo bool, pickingID int64) (moveID, originReturnedID int64) {
	t.Helper()
	record := map[string]interface{}{}
	if godo {
		records := h.godoSearchRecords(t, "stock.move",
			[]interface{}{[]interface{}{"picking_id", "=", pickingID}},
			[]interface{}{"id", "origin_returned_move_id"}, 10, "id asc")
		if len(records) != 1 {
			t.Fatalf("godo picking %d has %d moves, want 1", pickingID, len(records))
		}
		record = records[0]
	} else {
		record = h.odooReadMoveLink(t, pickingID)
	}
	return asInt64(record["id"]), m2oIDOrZero(record["origin_returned_move_id"])
}

// odooReadMoveLink reads a reference transfer's single move id and its
// origin_returned_move_id.
func (h *diffHarness) odooReadMoveLink(t *testing.T, pickingID int64) map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"picking_id", "=", pickingID}}},
		map[string]interface{}{"fields": []interface{}{"id", "origin_returned_move_id"}, "limit": 10, "order": "id asc"}, &rows); err != nil {
		t.Fatalf("reference search_read stock.move for picking %d failed: %v", pickingID, err)
	}
	if len(rows) != 1 {
		t.Fatalf("reference picking %d has %d moves, want 1", pickingID, len(rows))
	}
	return rows[0]
}
