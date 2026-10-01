package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"testing"
	"time"
)

// userErrorClass is the reference's exception class for a rejected stock
// unlink of a validated transfer.
const userErrorClass = "odoo.exceptions.UserError"

// Differential check for APP-STOCK-001: the incoming-receipt vertical slice.
//
// The reference database (godo_ref_apps) has the stock module installed, so
// both systems can be driven through the same lifecycle: create a product,
// create a stock.picking of the incoming type carrying one move for 5 units,
// confirm it, validate it, and observe:
//
//   - the picking state in order: draft -> assigned (ready) -> done
//   - the move state in the same order: draft -> assigned -> done
//   - the product's on-hand quantity afterwards (5 units at an internal location)
//   - whether a done picking can be deleted (the reference refuses with
//     UserError; godo must refuse with the same exception class)
//   - a second confirmed receipt whose move quantity is deliberately zeroed:
//     button_validate must raise the same no-quantities UserError on both sides
//     and leave the receipt ready, never the backorder wizard nor a done
//     transfer
//
// godo's product.product declares `is_storable`, matching the reference's
// product.template field, so a storable product is created and its value
// asserted equal to the reference's for the same step.
//
// godo keeps a product's on-hand from the stock.quant rows it writes on
// validation, so on-hand is compared against the reference's qty_available
// rather than against the raw quant table.
//
// Cleanup note: the reference will not delete a done picking or the product a
// done move points at. This test therefore archives the product and leaves the
// done picking in place; both carry the ZQ7 marker and are listed in the
// APP-STOCK-001 MATRIX evidence.
func TestStockReceiptDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping stock receipt differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
			"set ODOO_REFERENCE_APPS_DB to a database with the stock module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "stock.picking", "fields_get",
		[]interface{}{[]interface{}{"state"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no stock.picking model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the stock module installed", refDB, err)
	}
	if !h.godoHasModel(t, "stock.picking") {
		t.Skipf("godo at %s does not expose stock.picking; skipping receipt differential", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("%s-Stock-Receipt-%s", seedPrefix, suffix)
	pickName := fmt.Sprintf("%s/IN/%s", seedPrefix, suffix)

	var (
		gProduct, oProduct int64
		gPicking, oPicking int64
		validated          bool
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// A done picking cannot be deleted on either side, so a run that
		// validated leaves the picking (and the product its done move points at)
		// behind, prefixed ZQ7 and recorded in the MATRIX evidence. A run that
		// failed before validation has nothing immutable to preserve.
		if !validated {
			if oPicking != 0 {
				h.odooUnlinkModel(t, "stock.picking", oPicking)
			}
			if gPicking != 0 {
				h.godoDeleteModel(t, "stock.picking", gPicking)
			}
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	// Step 1: a product on both systems, both marked storable. The reference's
	// product template carries `is_storable` and godo's product.product now
	// declares the same field, so the value is asserted rather than recorded as
	// a divergence.
	gProduct, gStorable := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	oStorable := h.odooReadFields(t, "product.product", oProduct, []interface{}{"is_storable", "name"})["is_storable"]
	if oStorable != true {
		t.Fatalf("reference product is_storable = %v, want true (product.template is_storable)", oStorable)
	}
	if gStorable != oStorable {
		t.Fatalf("is_storable diverges: godo %v != reference %v", gStorable, oStorable)
	}
	t.Logf("equivalent: create storable product -> is_storable=true on both systems")

	// Step 2: an incoming receipt. The reference derives source/destination from
	// the incoming picking type; godo's seeded type has a destination but no
	// source, so it is resolved from the seeded supplier location the reference
	// also treats as the default source.
	oType := h.odooPickingType(t, "incoming")
	oSrc := m2oIDOrZero(oType["default_location_src_id"])
	oDst := m2oIDOrZero(oType["default_location_dest_id"])
	gType := h.godoPickingType(t, "incoming")
	gSrc := m2oIDOrZero(gType["default_location_src_id"])
	if gSrc == 0 {
		gSrc = h.godoLocationByUsage(t, "supplier")
	}
	gDst := m2oIDOrZero(gType["default_location_dest_id"])
	if gDst == 0 {
		gDst = h.godoLocationByUsage(t, "internal")
	}
	if oSrc == 0 || oDst == 0 || gSrc == 0 || gDst == 0 {
		t.Fatalf("could not resolve receipt locations: odoo(%d->%d) godo(%d->%d)", oSrc, oDst, gSrc, gDst)
	}

	oPicking = h.odooCreateModel(t, "stock.picking", map[string]interface{}{
		"name":             pickName,
		"picking_type_id":  m2oIDOrZero(oType["id"]),
		"location_id":      oSrc,
		"location_dest_id": oDst,
		"move_ids_without_package": []interface{}{[]interface{}{0, 0, map[string]interface{}{
			"name": name, "product_id": oProduct, "product_uom_qty": 5.0,
			"location_id": oSrc, "location_dest_id": oDst,
		}}},
	})
	gPicking = h.godoCreateModel(t, "stock.picking", map[string]interface{}{
		"name":             pickName,
		"picking_type_id":  gType["id"],
		"location_id":      gSrc,
		"location_dest_id": gDst,
	})
	h.godoCreateModel(t, "stock.move", map[string]interface{}{
		"name": name, "product_id": gProduct, "product_uom_qty": 5.0,
		"location_id": gSrc, "location_dest_id": gDst, "picking_id": gPicking,
	})

	// Step 3: state after create is draft and one move exists. picked starts
	// false: the reference writes it only in button_validate.
	h.compareReceiptState(t, "create", gPicking, oPicking, "draft")
	h.compareMoveStates(t, "create", gPicking, oPicking, []string{"draft"})
	h.compareMovePicked(t, "create", gPicking, oPicking, false)

	// Step 4: confirm, which reserves the 5 units: draft -> assigned/ready.
	// action_confirm still leaves picked false.
	h.runPickingMethod(t, "stock.picking", "action_confirm", gPicking, oPicking)
	h.compareReceiptState(t, "action_confirm", gPicking, oPicking, "assigned")
	h.compareMoveStates(t, "action_confirm", gPicking, oPicking, []string{"assigned"})
	h.compareMovePicked(t, "action_confirm", gPicking, oPicking, false)

	// Step 5: validate, which moves the goods: assigned -> done. button_validate
	// auto-picks the move (the reference's _pre_action_done_hook) before it
	// completes, so a done receipt's move reads picked true.
	h.runPickingMethod(t, "stock.picking", "button_validate", gPicking, oPicking)
	validated = true
	h.compareReceiptState(t, "button_validate", gPicking, oPicking, "done")
	h.compareMoveStates(t, "button_validate", gPicking, oPicking, []string{"done"})
	h.compareMovePicked(t, "button_validate", gPicking, oPicking, true)

	// Step 6: on-hand quantity is 5 units on both systems.
	gOnHand := h.godoOnHand(t, gProduct)
	oOnHand := h.odooOnHand(t, oProduct)
	if oOnHand != 5.0 {
		t.Fatalf("reference qty_available = %v, want 5.0 after validating a 5-unit receipt", oOnHand)
	}
	if gOnHand != oOnHand {
		t.Fatalf("on-hand quantity diverges: godo %v != reference %v", gOnHand, oOnHand)
	}
	t.Logf("equivalent: on-hand quantity -> %.1f on both systems", gOnHand)

	// Step 7: a done picking cannot be deleted. The reference raises UserError;
	// godo must refuse with the same class, not silently delete the transfer.
	_, gClass, err := h.godoExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{gPicking}}, nil)
	if err != nil {
		t.Fatalf("godo unlink transport failure: %v", err)
	}
	_, oClass, err := h.odooExecuteKW(t, "stock.picking", "unlink", []interface{}{[]interface{}{oPicking}}, nil)
	if err != nil {
		t.Fatalf("reference unlink transport failure: %v", err)
	}
	if oClass == nil {
		t.Fatalf("reference deleted a done picking; the pinned assumption no longer holds")
	}
	if oClass.Name != userErrorClass {
		t.Fatalf("reference unlink of a done picking raised %q, want %q", oClass.Name, userErrorClass)
	}
	if gClass == nil {
		t.Fatalf("godo deleted a done picking where the reference raises %s", userErrorClass)
	}
	if gClass.Name != oClass.Name {
		t.Fatalf("done-picking unlink diverges: godo raises %q, reference raises %q", gClass.Name, oClass.Name)
	}
	if survivors := h.godoReadFields(t, "stock.picking", gPicking, []interface{}{"state"}); survivors == nil {
		t.Fatalf("godo done picking %d disappeared after the refused unlink", gPicking)
	}
	t.Logf("equivalent: unlink of a done picking -> both raise %s and keep the picking", oClass.Name)

	// Step 8: a confirmed receipt whose move quantity is deliberately zeroed is
	// refused, not completed and not sent to the backorder wizard. A receipt's
	// confirm already wrote quantity = demand (step 4), so only a client that
	// lowers it to zero reaches this guard; a partly received receipt (quantity
	// 2) keeps taking the wizard (TestStockReceiptBackorderDifferential). The
	// reference raises the same no-quantities UserError it raises for an outgoing
	// transfer that reserved nothing, and leaves the receipt ready; the probe is
	// never validated, so it is cancelled and unlinked again on both sides.
	zeroName := fmt.Sprintf("%s/IN-Z0/%s", seedPrefix, suffix)
	var gZero, oZero int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if oZero != 0 {
			h.odooExecuteKW(t, "stock.picking", "action_cancel", []interface{}{[]interface{}{oZero}}, nil)
			h.odooUnlinkModel(t, "stock.picking", oZero)
			oZero = 0
		}
		if gZero != 0 {
			h.godoDeleteModel(t, "stock.picking", gZero)
			gZero = 0
		}
	})
	oZero = h.odooCreatePickingWithMove(t, zeroName, m2oIDOrZero(oType["id"]), oSrc, oDst, oProduct, 5.0)
	gZero = h.godoCreatePickingWithMove(t, zeroName, asInt64(gType["id"]), gSrc, gDst, gProduct, 5.0)
	h.runPickingMethod(t, "stock.picking", "action_confirm", gZero, oZero)
	h.writeModelRPC(t, "godo", "stock.move", h.firstMoveID(t, "godo", gZero), map[string]interface{}{"quantity": 0.0})
	h.writeModelRPC(t, "reference", "stock.move", h.firstMoveID(t, "reference", oZero), map[string]interface{}{"quantity": 0.0})
	h.compareValidateWithoutReservationError(t, "zeroed receipt button_validate", gZero, oZero)
	h.compareReceiptState(t, "zeroed receipt button_validate", gZero, oZero, "assigned")

	t.Logf("ZQ7 leftovers in the pinned reference: picking %d (%s, state=done) and archived product %d (%s); "+
		"both recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence", oPicking, pickName, oProduct, name)
}

// godoCreateStorableProduct creates the ZQ7 product with is_storable=true and
// returns its id and the value read back. godo's product.product declares the
// field (product module migration 000003), so a rejected create or an
// unreadable value is a failure rather than a recorded divergence.
func (h *diffHarness) godoCreateStorableProduct(t *testing.T, name string) (int64, interface{}) {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/product.product",
		map[string]interface{}{"name": name, "is_storable": true}, &out); err != nil {
		t.Fatalf("godo create product.product with is_storable failed: %v", err)
	}
	if out.ID == 0 {
		t.Fatalf("godo create product.product with is_storable returned no id")
	}
	// Creating with the value is not enough: godo must also declare the field,
	// otherwise it cannot be read back and the two systems cannot be compared.
	return out.ID, h.godoReadFields(t, "product.product", out.ID, []interface{}{"is_storable"})["is_storable"]
}

// godoHasModel reports whether godo's REST model API exposes the model.
func (h *diffHarness) godoHasModel(t *testing.T, model string) bool {
	t.Helper()
	var out struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", 0}},
		"fields": []interface{}{"id"},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &out); err != nil {
		return false
	}
	return true
}

// godoReadFields reads one row by id through godo's REST search_read, returning
// its requested field projection.
func (h *diffHarness) godoReadFields(t *testing.T, model string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", id}},
		"fields": fields,
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read %s %d failed: %v", model, id, err)
	}
	if len(envelope.Records) != 1 {
		t.Fatalf("godo search_read %s %d returned %d rows, want 1", model, id, len(envelope.Records))
	}
	return envelope.Records[0]
}

// odooReadFields reads one row by id through the reference's read().
func (h *diffHarness) odooReadFields(t *testing.T, model string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, "read", []interface{}{[]interface{}{id}, fields}, nil, &rows); err != nil {
		t.Fatalf("reference read %s %d failed: %v", model, id, err)
	}
	if len(rows) != 1 {
		t.Fatalf("reference read %s %d returned %d rows, want 1", model, id, len(rows))
	}
	return rows[0]
}

// godoPickingType resolves the incoming operation type godo seeds.
func (h *diffHarness) godoPickingType(t *testing.T, code string) map[string]interface{} {
	t.Helper()
	records := h.godoSearchRecords(t, "stock.picking.type",
		[]interface{}{[]interface{}{"code", "=", code}},
		[]interface{}{"id", "code", "default_location_src_id", "default_location_dest_id"}, 1, "id asc")
	if len(records) == 0 {
		t.Fatalf("godo has no stock.picking.type with code %q", code)
	}
	return records[0]
}

// odooPickingType resolves the reference's operation type for a code.
func (h *diffHarness) odooPickingType(t *testing.T, code string) map[string]interface{} {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.picking.type", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"code", "=", code}}},
		map[string]interface{}{
			"fields": []interface{}{"id", "code", "default_location_src_id", "default_location_dest_id"},
			"limit":  1,
		}, &rows); err != nil {
		t.Fatalf("reference search_read stock.picking.type failed: %v", err)
	}
	if len(rows) == 0 {
		t.Fatalf("reference has no stock.picking.type with code %q", code)
	}
	return rows[0]
}

// godoLocationByUsage finds a seeded location with the given usage.
func (h *diffHarness) godoLocationByUsage(t *testing.T, usage string) int64 {
	t.Helper()
	records := h.godoSearchRecords(t, "stock.location",
		[]interface{}{[]interface{}{"usage", "=", usage}},
		[]interface{}{"id", "usage"}, 1, "id asc")
	if len(records) == 0 {
		return 0
	}
	return asInt64(records[0]["id"])
}

// godoSearchRecords is the generic REST search_read helper for the models in
// this scenario.
func (h *diffHarness) godoSearchRecords(t *testing.T, model string, domain, fields []interface{}, limit int, order string) []map[string]interface{} {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{"domain": domain, "fields": fields, "limit": limit, "order": order}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read %s failed: %v", model, err)
	}
	return envelope.Records
}

// runPickingMethod invokes a workflow method on both sides and fails on either
// side's error, so a state comparison below reports a state divergence rather
// than a swallowed call failure.
func (h *diffHarness) runPickingMethod(t *testing.T, model, method string, gID, oID int64) {
	t.Helper()
	_, gClass, err := h.godoExecuteKW(t, model, method, []interface{}{[]interface{}{gID}}, nil)
	if err != nil {
		t.Fatalf("godo %s transport failure: %v", method, err)
	}
	if gClass != nil {
		t.Fatalf("godo %s failed: %s: %s", method, gClass.Name, gClass.Message)
	}
	_, oClass, err := h.odooExecuteKW(t, model, method, []interface{}{[]interface{}{oID}}, nil)
	if err != nil {
		t.Fatalf("reference %s transport failure: %v", method, err)
	}
	if oClass != nil {
		t.Fatalf("reference %s failed: %s: %s", method, oClass.Name, oClass.Message)
	}
}

// compareReceiptState asserts the reference reached want and godo matches it.
func (h *diffHarness) compareReceiptState(t *testing.T, step string, gID, oID int64, want string) {
	t.Helper()
	gState, _ := h.godoReadFields(t, "stock.picking", gID, []interface{}{"state"})["state"].(string)
	oState, _ := h.odooReadFields(t, "stock.picking", oID, []interface{}{"state"})["state"].(string)
	if oState != want {
		t.Fatalf("reference picking state after %s = %q, want %q", step, oState, want)
	}
	if gState != oState {
		t.Fatalf("picking state after %s diverges: godo %q != reference %q", step, gState, oState)
	}
	t.Logf("equivalent: picking state after %s -> %q on both systems", step, gState)
}

// compareMoveStates asserts both pickings carry the same number of moves in the
// same states after a workflow step. States are compared as a sorted multiset so
// a split/merge of the one move still shows up as a count difference.
func (h *diffHarness) compareMoveStates(t *testing.T, step string, gPicking, oPicking int64, want []string) {
	t.Helper()
	gStates := h.godoMoveStates(t, gPicking)
	oStates := h.odooMoveStates(t, oPicking)
	sort.Strings(want)
	if !equalStrings(oStates, want) {
		t.Fatalf("reference move states after %s = %v, want %v", step, oStates, want)
	}
	if !equalStrings(gStates, oStates) {
		t.Fatalf("move states after %s diverge: godo %v != reference %v", step, gStates, oStates)
	}
	t.Logf("equivalent: move states after %s -> %v on both systems", step, gStates)
}

func (h *diffHarness) godoMoveStates(t *testing.T, pickingID int64) []string {
	t.Helper()
	records := h.godoSearchRecords(t, "stock.move",
		[]interface{}{[]interface{}{"picking_id", "=", pickingID}},
		[]interface{}{"id", "state"}, 100, "id asc")
	states := make([]string, 0, len(records))
	for _, record := range records {
		state, _ := record["state"].(string)
		states = append(states, state)
	}
	return states
}

func (h *diffHarness) odooMoveStates(t *testing.T, pickingID int64) []string {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "stock.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"picking_id", "=", pickingID}}},
		map[string]interface{}{"fields": []interface{}{"state"}, "limit": 100}, &rows); err != nil {
		t.Fatalf("reference search_read stock.move failed: %v", err)
	}
	states := make([]string, 0, len(rows))
	for _, row := range rows {
		state, _ := row["state"].(string)
		states = append(states, state)
	}
	return states
}

// godoOnHand sums the product's quants at internal locations, which is what the
// reference's qty_available reports.
func (h *diffHarness) godoOnHand(t *testing.T, productID int64) float64 {
	t.Helper()
	internal := map[int64]bool{}
	for _, loc := range h.godoSearchRecords(t, "stock.location",
		[]interface{}{[]interface{}{"usage", "=", "internal"}},
		[]interface{}{"id"}, 1000, "id asc") {
		internal[asInt64(loc["id"])] = true
	}
	var total float64
	for _, quant := range h.godoSearchRecords(t, "stock.quant",
		[]interface{}{[]interface{}{"product_id", "=", productID}},
		[]interface{}{"quantity", "location_id"}, 1000, "id asc") {
		if !internal[m2oIDOrZero(quant["location_id"])] {
			continue
		}
		value, ok := numericFrom(quant["quantity"])
		if !ok {
			t.Fatalf("godo quant quantity is %T (%v), want a JSON number", quant["quantity"], quant["quantity"])
		}
		total += value
	}
	return total
}

func (h *diffHarness) odooOnHand(t *testing.T, productID int64) float64 {
	t.Helper()
	record := h.odooReadFields(t, "product.product", productID, []interface{}{"qty_available"})
	value, ok := numericFrom(record["qty_available"])
	if !ok {
		t.Fatalf("reference qty_available is %T (%v), want a JSON number", record["qty_available"], record["qty_available"])
	}
	return value
}

// godoArchiveModel archives a product over REST; there is no delete for a
// product referenced by a done move.
func (h *diffHarness) godoArchiveModel(t *testing.T, model string, id int64) {
	if err := h.godo.ModelRequest(h.ctx, http.MethodPut,
		fmt.Sprintf("/api/v1/%s/%d", model, id), map[string]interface{}{"active": false}, nil); err != nil {
		h.logf("godo archive %s id %d failed: %v", model, id, err)
	}
}

// odooArchiveModel archives a reference product whose done move blocks unlink.
// It reports a failure instead of swallowing it: archiving is the last cleanup
// step and a row that survives it is a leak the next run should not have to
// rediscover.
func (h *diffHarness) odooArchiveModel(t *testing.T, model string, id int64) {
	if err := h.odoo.ExecuteKW(h.ctx, model, "write",
		[]interface{}{[]interface{}{id}, map[string]interface{}{"active": false}}, nil, nil); err != nil {
		if !h.odooRecordExists(model, id) {
			return // already gone; the failure was a harmless double cleanup
		}
		h.reportReferenceCleanup(t, "reference archive %s id %d failed and the row remains: %v", model, id, err)
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// Differential check for APP-STOCK-001: a partly received incoming transfer
// takes the backorder wizard.
//
// The reference's button_validate does not complete a transfer that did not
// reach its demand; it returns the stock.backorder.confirmation action and asks
// the user to choose. godo previously sent every receipt straight to
// completePicking, so a receipt completed with whatever quantity it carried.
// This test pins the incoming side of the same decision the delivery
// differential pins for outgoing transfers:
//
//  1. a confirmed receipt of 5 defaults its move quantity to the demand at
//     confirm, so validating it directly completes in full with no wizard;
//  2. a confirmed receipt whose move quantity is lowered to 2 returns the
//     wizard, and the wizard's process choice completes the receipt at 2 and
//     leaves an assigned backorder for the remaining 3;
//  3. the wizard's No Backorder choice (process_cancel_backorder) completes the
//     receipt at 2, keeps the original demand at 5 and creates no backorder.
//
// The reference's create_backorder decision reads only the quantity against the
// demand, so godo's validatePicking applies it to receipts too, after the
// outgoing/internal reservation guard that receipts do not need.
//
// Cleanup note: the reference will not delete a done transfer or the product a
// done move points at, so the three validated receipts and the product remain,
// carrying the ZQ7 marker and listed in the APP-STOCK-001 MATRIX evidence. The
// pending backorder and the transient wizards are deleted.
func TestStockReceiptBackorderDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping stock receipt backorder differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
		t.Skipf("godo at %s does not expose stock.picking; skipping receipt backorder differential", godoURL)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := fmt.Sprintf("%s-Stock-Receipt-BO-%s", seedPrefix, suffix)

	var (
		gProduct, oProduct int64
		gPending, oPending []int64
	)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		// A done transfer cannot be deleted on either side, so only the pending
		// backorder is removable. The reference refuses to unlink an assigned
		// transfer (its moves must be draft or cancelled), so cancel it first.
		// The product is archived, not deleted, because a done move pins it.
		for _, id := range oPending {
			h.odooExecuteKW(t, "stock.picking", "action_cancel", []interface{}{[]interface{}{id}}, nil)
			h.odooUnlinkModel(t, "stock.picking", id)
		}
		for _, id := range gPending {
			h.godoDeleteModel(t, "stock.picking", id)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
	})

	gProduct, gStorable := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	oStorable := h.odooReadFields(t, "product.product", oProduct, []interface{}{"is_storable"})["is_storable"]
	if oStorable != true || gStorable != oStorable {
		t.Fatalf("storable product diverges: godo %v, reference %v", gStorable, oStorable)
	}

	oType := h.odooPickingType(t, "incoming")
	oSrc := m2oIDOrZero(oType["default_location_src_id"])
	oDst := m2oIDOrZero(oType["default_location_dest_id"])
	gType := h.godoPickingType(t, "incoming")
	gSrc := m2oIDOrZero(gType["default_location_src_id"])
	if gSrc == 0 {
		gSrc = h.godoLocationByUsage(t, "supplier")
	}
	gDst := m2oIDOrZero(gType["default_location_dest_id"])
	if gDst == 0 {
		gDst = h.godoLocationByUsage(t, "internal")
	}
	if oSrc == 0 || oDst == 0 || gSrc == 0 || gDst == 0 {
		t.Fatalf("could not resolve receipt locations: odoo(%d->%d) godo(%d->%d)", oSrc, oDst, gSrc, gDst)
	}

	// makeReceipt creates and confirms a 5-unit incoming receipt on both systems
	// and returns the picking and move ids.
	makeReceipt := func(tag string) (gPicking, oPicking, gMove, oMove int64) {
		pickName := fmt.Sprintf("%s/IN-BO-%s-%s", seedPrefix, tag, suffix)
		oPicking = h.odooCreatePickingWithMove(t, pickName, m2oIDOrZero(oType["id"]), oSrc, oDst, oProduct, 5.0)
		gPicking = h.godoCreatePickingWithMove(t, pickName, asInt64(gType["id"]), gSrc, gDst, gProduct, 5.0)
		h.runPickingMethod(t, "stock.picking", "action_confirm", gPicking, oPicking)
		return gPicking, oPicking, h.firstMoveID(t, "godo", gPicking), h.firstMoveID(t, "reference", oPicking)
	}

	// Step 1: a receipt with no quantity written defaults its move quantity to
	// the demand at confirm and validates in full with no wizard.
	gR3, oR3, gM3, oM3 := makeReceipt("FULL")
	h.compareReceiptMoveFields(t, "confirm full receipt", gM3, oM3, 5.0, 5.0)
	h.compareMovePickedByID(t, "confirm full receipt", gM3, oM3, false)
	gResult, gClass, err := h.godoExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{gR3}}, nil)
	if err != nil || gClass != nil {
		t.Fatalf("godo button_validate full receipt failed: %v %+v", err, gClass)
	}
	if _, oClass, err := h.odooExecuteKW(t, "stock.picking", "button_validate", []interface{}{[]interface{}{oR3}}, nil); err != nil || oClass != nil {
		t.Fatalf("reference button_validate full receipt failed: %v %+v", err, oClass)
	}
	if gResult != true {
		t.Fatalf("godo button_validate full receipt returned %v (%T), want true with no wizard", gResult, gResult)
	}
	h.compareReceiptState(t, "full receipt button_validate", gR3, oR3, "done")
	h.compareMoveStates(t, "full receipt button_validate", gR3, oR3, []string{"done"})
	h.compareMoveDemandAndQuantity(t, "full receipt button_validate", gR3, oR3, 5.0, 5.0)
	h.compareMovePickedByID(t, "full receipt button_validate", gM3, oM3, true)

	// Step 2: a receipt lowered to 2 asks for a backorder, and process completes
	// it at 2 and leaves an assigned backorder carrying the remaining 3.
	gR1, oR1, gM1, oM1 := makeReceipt("PART")
	h.compareReceiptMoveFields(t, "confirm partial receipt", gM1, oM1, 5.0, 5.0)
	h.compareMovePickedByID(t, "confirm partial receipt", gM1, oM1, false)
	h.writeModelRPC(t, "godo", "stock.move", gM1, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oM1, map[string]interface{}{"quantity": 2.0})
	h.compareMovePickedByID(t, "partly received receipt write quantity", gM1, oM1, false)
	h.compareButtonValidateBackorderAction(t, "partly received receipt button_validate", gR1, oR1)
	h.compareReceiptState(t, "partly received receipt button_validate", gR1, oR1, "assigned")
	h.compareMovePickedByID(t, "partly received receipt button_validate", gM1, oM1, true)

	gWizard := h.godoCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(gR1))
	oWizard := h.odooCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(oR1))
	h.runBackorderChoice(t, "process", gWizard, oWizard, gR1, oR1)
	h.godoDeleteModel(t, "stock.backorder.confirmation", gWizard)

	h.compareReceiptState(t, "partly received receipt process", gR1, oR1, "done")
	h.compareMoveStates(t, "partly received receipt process", gR1, oR1, []string{"done"})
	h.compareMoveDemandAndQuantity(t, "partly received receipt process", gR1, oR1, 2.0, 2.0)
	h.compareMovePickedByID(t, "partly received receipt process", gM1, oM1, true)
	h.compareOnHand(t, "partly received receipt process", gProduct, oProduct, 7.0)
	gBackorder := h.godoBackorderOf(t, gR1)
	oBackorder := h.odooBackorderOf(t, oR1)
	h.compareReceiptBackorder(t, "partly received receipt process", gBackorder, oBackorder, gR1, oR1, 3.0)
	h.compareMovePickedByID(t, "partly received receipt process backorder",
		h.firstMoveID(t, "godo", gBackorder), h.firstMoveID(t, "reference", oBackorder), false)
	gPending = append(gPending, gBackorder)
	oPending = append(oPending, oBackorder)

	// Step 3: the wizard's No Backorder choice completes a receipt at 2, keeps
	// the original demand at 5 and creates no backorder.
	gR2, oR2, gM2, oM2 := makeReceipt("CANCEL")
	h.compareMovePickedByID(t, "confirm cancel receipt", gM2, oM2, false)
	h.writeModelRPC(t, "godo", "stock.move", gM2, map[string]interface{}{"quantity": 2.0})
	h.writeModelRPC(t, "reference", "stock.move", oM2, map[string]interface{}{"quantity": 2.0})
	h.compareMovePickedByID(t, "partly received receipt cancel write quantity", gM2, oM2, false)
	h.compareButtonValidateBackorderAction(t, "partly received receipt cancel button_validate", gR2, oR2)
	h.compareMovePickedByID(t, "partly received receipt cancel button_validate", gM2, oM2, true)
	gWizard2 := h.godoCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(gR2))
	oWizard2 := h.odooCreateModel(t, "stock.backorder.confirmation", backorderWizardValues(oR2))
	h.runBackorderChoice(t, "process_cancel_backorder", gWizard2, oWizard2, gR2, oR2)
	h.godoDeleteModel(t, "stock.backorder.confirmation", gWizard2)
	h.compareReceiptState(t, "partly received receipt process_cancel_backorder", gR2, oR2, "done")
	h.compareMoveStates(t, "partly received receipt process_cancel_backorder", gR2, oR2, []string{"done"})
	h.compareMoveDemandAndQuantity(t, "partly received receipt process_cancel_backorder", gR2, oR2, 5.0, 2.0)
	h.compareMovePickedByID(t, "partly received receipt process_cancel_backorder", gM2, oM2, true)
	h.compareOnHand(t, "partly received receipt process_cancel_backorder", gProduct, oProduct, 9.0)
	h.compareNoBackorder(t, "partly received receipt process_cancel_backorder", gR2, oR2)
}

// compareReceiptMoveFields asserts a single move's demand and quantity match on
// both systems and equal the wanted values. It is the receipt counterpart of
// compareMoveDemandAndQuantity that also runs before validation, when the move
// is not done yet.
func (h *diffHarness) compareReceiptMoveFields(t *testing.T, step string, gMove, oMove int64, wantDemand, wantQuantity float64) {
	t.Helper()
	gRecord := h.godoReadFields(t, "stock.move", gMove, []interface{}{"product_uom_qty", "quantity"})
	oRecord := h.odooReadFields(t, "stock.move", oMove, []interface{}{"product_uom_qty", "quantity"})
	gDemand, _ := numericFrom(gRecord["product_uom_qty"])
	oDemand, _ := numericFrom(oRecord["product_uom_qty"])
	gQuantity, _ := numericFrom(gRecord["quantity"])
	oQuantity, _ := numericFrom(oRecord["quantity"])
	if oDemand != wantDemand || oQuantity != wantQuantity {
		t.Fatalf("reference %s move demand/quantity = %v/%v, want %v/%v", step, oDemand, oQuantity, wantDemand, wantQuantity)
	}
	if gDemand != oDemand || gQuantity != oQuantity {
		t.Fatalf("%s move diverges: godo demand/quantity %v/%v != reference %v/%v", step, gDemand, gQuantity, oDemand, oQuantity)
	}
	t.Logf("equivalent: %s leaves move demand %v quantity %v on both systems", step, gDemand, gQuantity)
}

// compareReceiptBackorder asserts a receipt backorder is assigned, links back
// to the original transfer the same way on both systems, and carries the
// unfulfilled remainder as both its demand and its quantity (an incoming
// backorder move's quantity defaults to its demand).
func (h *diffHarness) compareReceiptBackorder(t *testing.T, step string, gBackorder, oBackorder, gOrig, oOrig int64, wantRemainder float64) {
	t.Helper()
	gRecord := h.godoReadFields(t, "stock.picking", gBackorder, []interface{}{"state", "backorder_id"})
	oRecord := h.odooReadFields(t, "stock.picking", oBackorder, []interface{}{"state", "backorder_id"})
	gState, _ := gRecord["state"].(string)
	oState, _ := oRecord["state"].(string)
	if oState != "assigned" {
		t.Fatalf("reference %s backorder state = %q, want assigned", step, oState)
	}
	if gState != oState {
		t.Fatalf("%s backorder state diverges: godo %q != reference %q", step, gState, oState)
	}
	if link := m2oIDOrZero(gRecord["backorder_id"]); link != gOrig {
		t.Fatalf("godo %s backorder backorder_id = %d, want original %d", step, link, gOrig)
	}
	if link := m2oIDOrZero(oRecord["backorder_id"]); link != oOrig {
		t.Fatalf("reference %s backorder backorder_id = %d, want original %d", step, link, oOrig)
	}
	h.compareMoveDemandAndQuantity(t, step+" backorder", gBackorder, oBackorder, wantRemainder, wantRemainder)
	t.Logf("equivalent: %s leaves an assigned backorder linked to the original carrying the %v remainder on both systems", step, wantRemainder)
}

// runBackorderChoice invokes a stock.backorder.confirmation choice (process or
// process_cancel_backorder) on both systems with the context the reference's
// button_validate action carries, and fails on either side's error.
func (h *diffHarness) runBackorderChoice(t *testing.T, method string, gWizard, oWizard, gPicking, oPicking int64) {
	t.Helper()
	h.compareWizardPickIDs(t, method+" wizard", gWizard, oWizard, gPicking, oPicking)
	kwargs := func(id int64) map[string]interface{} {
		return map[string]interface{}{"context": map[string]interface{}{"button_validate_picking_ids": []interface{}{id}}}
	}
	if _, gClass, err := h.godoExecuteKW(t, "stock.backorder.confirmation", method,
		[]interface{}{[]interface{}{gWizard}}, kwargs(gPicking)); err != nil {
		t.Fatalf("godo backorder confirmation %s transport failure: %v", method, err)
	} else if gClass != nil {
		t.Fatalf("godo backorder confirmation %s failed: %s: %s", method, gClass.Name, gClass.Message)
	}
	if _, oClass, err := h.odooExecuteKW(t, "stock.backorder.confirmation", method,
		[]interface{}{[]interface{}{oWizard}}, kwargs(oPicking)); err != nil {
		t.Fatalf("reference backorder confirmation %s transport failure: %v", method, err)
	} else if oClass != nil {
		t.Fatalf("reference backorder confirmation %s failed: %s: %s", method, oClass.Name, oClass.Message)
	}
}

// compareMovePicked asserts the single move of a transfer reads the same picked
// value on both systems and that the reference equals want. picked is the
// reference's stock.move boolean: button_validate's _pre_action_done_hook sets
// it on a transfer's moves before the backorder decision when the transfer
// holds a quantity and none of its moves is picked, so a freshly created or
// confirmed transfer reads false and one whose button_validate has run (whether
// it completed or asked for a backorder) reads true.
func (h *diffHarness) compareMovePicked(t *testing.T, step string, gPicking, oPicking int64, want bool) {
	t.Helper()
	h.compareMovePickedByID(t, step, h.firstMoveID(t, "godo", gPicking), h.firstMoveID(t, "reference", oPicking), want)
}

// compareMovePickedByID is compareMovePicked for a move already identified by
// id, used to read the picked value on the original move after the wizard split
// it and on the backorder move the split created.
func (h *diffHarness) compareMovePickedByID(t *testing.T, step string, gMove, oMove int64, want bool) {
	t.Helper()
	gPicked, _ := h.godoReadFields(t, "stock.move", gMove, []interface{}{"picked"})["picked"].(bool)
	oPicked, _ := h.odooReadFields(t, "stock.move", oMove, []interface{}{"picked"})["picked"].(bool)
	if oPicked != want {
		t.Fatalf("reference %s picked = %v, want %v", step, oPicked, want)
	}
	if gPicked != oPicked {
		t.Fatalf("%s picked diverges: godo %v != reference %v", step, gPicked, oPicked)
	}
	t.Logf("equivalent: %s picked=%v on both systems", step, want)
}
