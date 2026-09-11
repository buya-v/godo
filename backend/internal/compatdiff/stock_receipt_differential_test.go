package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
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
//
// godo's product model has no `is_storable` field (the reference's product
// template does), so the storable-product step is recorded as a divergence
// rather than asserted. godo receipts do not gate on storability, so the rest
// of the lifecycle is still comparable.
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

	// Step 1: a product on both systems. The reference's product template
	// carries `is_storable`; godo's product model does not, so the field is
	// rejected and the product is created without it. That is recorded as a
	// divergence for this step instead of aborting the receipt comparison the
	// rest of the test is about.
	gProduct, gStorable, gStorableField := h.godoCreateStorableProduct(t, name)
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name, "is_storable": true})
	oStorable := h.odooReadFields(t, "product.product", oProduct, []interface{}{"is_storable", "name"})["is_storable"]
	if oStorable != true {
		t.Fatalf("reference product is_storable = %v, want true (product.template is_storable)", oStorable)
	}
	switch {
	case !gStorableField:
		t.Logf("divergent: create storable product -> reference is_storable=true, godo product.product has no is_storable field; continuing with the receipt comparison")
	case gStorable != oStorable:
		t.Fatalf("is_storable diverges: godo %v != reference %v", gStorable, oStorable)
	default:
		t.Logf("equivalent: create storable product -> is_storable=true on both systems")
	}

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

	// Step 3: state after create is draft and one move exists.
	h.compareReceiptState(t, "create", gPicking, oPicking, "draft")
	h.compareMoveStates(t, "create", gPicking, oPicking, []string{"draft"})

	// Step 4: confirm, which reserves the 5 units: draft -> assigned/ready.
	h.runPickingMethod(t, "stock.picking", "action_confirm", gPicking, oPicking)
	h.compareReceiptState(t, "action_confirm", gPicking, oPicking, "assigned")
	h.compareMoveStates(t, "action_confirm", gPicking, oPicking, []string{"assigned"})

	// Step 5: validate, which moves the goods: assigned -> done.
	h.runPickingMethod(t, "stock.picking", "button_validate", gPicking, oPicking)
	validated = true
	h.compareReceiptState(t, "button_validate", gPicking, oPicking, "done")
	h.compareMoveStates(t, "button_validate", gPicking, oPicking, []string{"done"})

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

	t.Logf("ZQ7 leftovers in the pinned reference: picking %d (%s, state=done) and archived product %d (%s); "+
		"both recorded in docs/compatibility/MATRIX.md APP-STOCK-001 evidence", oPicking, pickName, oProduct, name)
}

// godoCreateStorableProduct creates the ZQ7 product with is_storable=true and
// returns its id, the value read back, and whether godo supports the field.
// godo's product model has no is_storable, so the field is rejected and the
// product is created without it; the caller records that divergence. The same
// fallback keeps this test usable when a database carries a stray column that
// the model does not declare.
func (h *diffHarness) godoCreateStorableProduct(t *testing.T, name string) (int64, interface{}, bool) {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/product.product",
		map[string]interface{}{"name": name, "is_storable": true}, &out)
	if err != nil {
		if !strings.Contains(err.Error(), "is_storable") {
			t.Fatalf("godo create product.product with is_storable failed for an unrelated reason: %v", err)
		}
		return h.godoCreateModel(t, "product.product", map[string]interface{}{"name": name}), nil, false
	}
	if out.ID == 0 {
		t.Fatalf("godo create product.product with is_storable returned no id")
	}
	// Creating with the value is not enough: godo must also declare the field,
	// otherwise it cannot be read back and the two systems cannot be compared.
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", out.ID}},
		"fields": []interface{}{"is_storable"},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/product.product/search_read", body, &envelope); err != nil {
		return out.ID, nil, false
	}
	if len(envelope.Records) != 1 {
		return out.ID, nil, false
	}
	value, present := envelope.Records[0]["is_storable"]
	if !present {
		return out.ID, nil, false
	}
	return out.ID, value, true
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
func (h *diffHarness) odooArchiveModel(t *testing.T, model string, id int64) {
	if err := h.odoo.ExecuteKW(h.ctx, model, "write",
		[]interface{}{[]interface{}{id}, map[string]interface{}{"active": false}}, nil, nil); err != nil {
		h.logf("reference archive %s id %d failed: %v", model, id, err)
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
