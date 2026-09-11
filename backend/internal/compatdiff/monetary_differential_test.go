package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// rpc001Capability is the MATRIX.md row this scenario exercises. The bug is that
// godo serialized Postgres NUMERIC columns as decimal strings ("18.00") over
// JSON-RPC while the pinned Odoo reference returns JSON numbers (18.0). Clients
// that do arithmetic on read results break on the quoted form, so the scenario
// compares the JSON type, not just the printed value.
const rpc001Capability = "RPC-001"

var (
	rpc001LineFields  = []string{"price_subtotal", "price_tax", "price_total"}
	rpc001OrderFields = []string{"amount_untaxed", "amount_tax", "amount_total"}
)

// rpcExec matches the (result, rpcError, transportError) shape of the harness
// RPC helpers so the same scenario can drive either system.
type rpcExec func(model string, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error)

// jsonTypeName reports the JSON type a decoded value carries. It is the property
// the Odoo compatibility contract is about: a float/monetary field must be a
// "number", never a "string".
func jsonTypeName(value interface{}) string {
	switch value.(type) {
	case float64:
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	case nil:
		return "null"
	case []interface{}:
		return "array"
	case map[string]interface{}:
		return "object"
	default:
		return "unknown"
	}
}

// monetaryShape captures both the JSON type and the decoded value for each
// requested field, so Compare fails when either drifts.
func monetaryShape(fields []string, row map[string]interface{}) map[string]interface{} {
	shape := make(map[string]interface{}, len(fields))
	for _, field := range fields {
		value := row[field]
		shape[field] = map[string]interface{}{
			"json_type": jsonTypeName(value),
			"value":     value,
		}
	}
	return shape
}

func firstRecord(t *testing.T, side string, result interface{}) map[string]interface{} {
	t.Helper()
	rows, ok := result.([]interface{})
	if !ok || len(rows) == 0 {
		t.Fatalf("%s returned no records: %#v", side, result)
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("%s returned a record that is not an object: %#v", side, rows[0])
	}
	return row
}

func assertNumberJSONTypes(t *testing.T, side string, fields []string, row map[string]interface{}) {
	t.Helper()
	for _, field := range fields {
		if got := jsonTypeName(row[field]); got != "number" {
			t.Errorf("%s field %s is a JSON %s (%#v), want a JSON number", side, field, got, row[field])
		}
	}
}

func compareMonetaryJSON(t *testing.T, scenario string, fields []string, godoRow, odooRow map[string]interface{}) {
	t.Helper()
	reference := Observation{
		Scenario: scenario, Capability: rpc001Capability, Operation: "execute_kw read",
		Result: monetaryShape(fields, odooRow),
	}
	candidate := Observation{
		Scenario: scenario, Capability: rpc001Capability, Operation: "execute_kw read",
		Result: monetaryShape(fields, godoRow),
	}
	if err := Compare(reference, candidate, Options{}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

func createSaleOrder(t *testing.T, side string, exec rpcExec, partnerID int64) int64 {
	t.Helper()
	values := map[string]interface{}{
		"partner_id": partnerID,
		"order_line": []interface{}{[]interface{}{0, 0, map[string]interface{}{
			"name":            seedPrefix + "-RPC001-Monetary",
			"product_uom_qty": 2,
			"price_unit":      100,
			"discount":        10,
		}}},
	}
	result, rpcErr, err := exec("sale.order", "create", []interface{}{values}, nil)
	if err != nil {
		t.Fatalf("%s create sale.order transport failure: %v", side, err)
	}
	if rpcErr != nil {
		t.Fatalf("%s create sale.order failed: %+v", side, rpcErr)
	}
	id := asInt64(result)
	if id == 0 {
		t.Fatalf("%s create sale.order returned no id: %#v", side, result)
	}
	return id
}

func findSaleOrderLine(t *testing.T, side string, exec rpcExec, orderID int64) map[string]interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"order_id", "=", orderID}}
	fields := []interface{}{"id", "price_subtotal", "price_tax", "price_total"}
	result, rpcErr, err := exec("sale.order.line", "search_read", []interface{}{domain, fields}, nil)
	if err != nil {
		t.Fatalf("%s search sale.order.line transport failure: %v", side, err)
	}
	if rpcErr != nil {
		t.Fatalf("%s search sale.order.line failed: %+v", side, rpcErr)
	}
	return firstRecord(t, side+" sale.order.line", result)
}

func readRecord(t *testing.T, side string, exec rpcExec, model string, id int64, fields []string) map[string]interface{} {
	t.Helper()
	fieldsArg := make([]interface{}, len(fields))
	for i, field := range fields {
		fieldsArg[i] = field
	}
	result, rpcErr, err := exec(model, "read", []interface{}{[]interface{}{id}, fieldsArg}, nil)
	if err != nil {
		t.Fatalf("%s read %s transport failure: %v", side, model, err)
	}
	if rpcErr != nil {
		t.Fatalf("%s read %s failed: %+v", side, model, rpcErr)
	}
	return firstRecord(t, side+" "+model, result)
}

func unlinkSaleOrder(t *testing.T, side string, exec rpcExec, orderID int64) {
	t.Helper()
	_, rpcErr, err := exec("sale.order", "unlink", []interface{}{[]interface{}{orderID}}, nil)
	if err != nil {
		t.Logf("%s cleanup unlink sale.order transport failure: %v", side, err)
		return
	}
	if rpcErr != nil {
		t.Logf("%s cleanup unlink sale.order failed: %+v", side, rpcErr)
	}
}

// readGodoRESTRecord reads one record through the REST route so the JSON-RPC and
// REST surfaces are checked for the same JSON type contract.
func (h *diffHarness) readGodoRESTRecord(t *testing.T, model string, id int64) map[string]interface{} {
	t.Helper()
	var response struct {
		Record map[string]interface{} `json:"record"`
	}
	path := fmt.Sprintf("/api/v1/%s/%d", model, id)
	if err := h.godo.ModelRequest(h.ctx, http.MethodGet, path, nil, &response); err != nil {
		t.Fatalf("godo REST read %s failed: %v", path, err)
	}
	return response.Record
}

// referenceHasModel reports whether the pinned reference database has a model
// installed. The sale module only exists in the apps reference DB; without it
// there is nothing to compare against, so the scenario skips rather than fails.
func (h *diffHarness) referenceHasModel(t *testing.T, model string) bool {
	t.Helper()
	var rows []map[string]interface{}
	err := h.odoo.ExecuteKW(h.ctx, "ir.model", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"model", "=", model}}},
		map[string]interface{}{"fields": []interface{}{"id"}, "limit": 1}, &rows)
	return err == nil && len(rows) > 0
}

// TestDifferentialMonetaryJSONTypes creates a sale order on both systems, reads
// a monetary line field and the order totals over execute_kw read, and requires
// the JSON type to be a number on both sides. It also checks the godo REST
// route so the two read surfaces stay consistent.
func TestDifferentialMonetaryJSONTypes(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference not reachable at %s: %v", refURL, err)
	}
	t.Logf("pinned reference: %s (database %s)", version, refDB)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("authenticate reference %s: %v", refDB, err)
	}
	if !h.referenceHasModel(t, "sale.order") {
		t.Skipf("pinned reference database %s does not have the sale module installed", refDB)
	}

	godoExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.godoExecuteKW(t, model, method, args, kwargs)
	})
	odooExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.odooExecuteKW(t, model, method, args, kwargs)
	})

	godoPartnerResult, _, err := h.godoExecuteKW(t, "res.partner", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"is_company", "=", true}}, []interface{}{"id"}},
		map[string]interface{}{"limit": 1})
	if err != nil {
		t.Fatalf("godo search res.partner transport failure: %v", err)
	}
	godoPartner := asInt64(firstRecord(t, "godo res.partner", godoPartnerResult)["id"])

	odooPartnerResult, _, err := h.odooExecuteKW(t, "res.partner", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"is_company", "=", true}}, []interface{}{"id"}},
		map[string]interface{}{"limit": 1})
	if err != nil {
		t.Fatalf("reference search res.partner transport failure: %v", err)
	}
	odooPartner := asInt64(firstRecord(t, "reference res.partner", odooPartnerResult)["id"])

	t.Run("sale.order.line read returns JSON numbers", func(t *testing.T) {
		godoOrderID := createSaleOrder(t, "godo", godoExec, godoPartner)
		t.Cleanup(func() { unlinkSaleOrder(t, "godo", godoExec, godoOrderID) })
		odooOrderID := createSaleOrder(t, "reference", odooExec, odooPartner)
		t.Cleanup(func() { unlinkSaleOrder(t, "reference", odooExec, odooOrderID) })

		godoLineRef := findSaleOrderLine(t, "godo", godoExec, godoOrderID)
		odooLineRef := findSaleOrderLine(t, "reference", odooExec, odooOrderID)
		godoLineID := asInt64(godoLineRef["id"])
		odooLineID := asInt64(odooLineRef["id"])

		godoLine := readRecord(t, "godo", godoExec, "sale.order.line", godoLineID, rpc001LineFields)
		odooLine := readRecord(t, "reference", odooExec, "sale.order.line", odooLineID, rpc001LineFields)

		assertNumberJSONTypes(t, "pinned reference", rpc001LineFields, odooLine)
		assertNumberJSONTypes(t, "godo JSON-RPC", rpc001LineFields, godoLine)
		compareMonetaryJSON(t, "sale.order.line monetary JSON types", rpc001LineFields, godoLine, odooLine)

		restLine := h.readGodoRESTRecord(t, "sale.order.line", godoLineID)
		assertNumberJSONTypes(t, "godo REST", rpc001LineFields, restLine)
	})

	t.Run("sale.order totals read returns JSON numbers", func(t *testing.T) {
		godoOrderID := createSaleOrder(t, "godo", godoExec, godoPartner)
		t.Cleanup(func() { unlinkSaleOrder(t, "godo", godoExec, godoOrderID) })
		odooOrderID := createSaleOrder(t, "reference", odooExec, odooPartner)
		t.Cleanup(func() { unlinkSaleOrder(t, "reference", odooExec, odooOrderID) })

		godoOrder := readRecord(t, "godo", godoExec, "sale.order", godoOrderID, rpc001OrderFields)
		odooOrder := readRecord(t, "reference", odooExec, "sale.order", odooOrderID, rpc001OrderFields)

		assertNumberJSONTypes(t, "pinned reference", rpc001OrderFields, odooOrder)
		assertNumberJSONTypes(t, "godo JSON-RPC", rpc001OrderFields, godoOrder)
		compareMonetaryJSON(t, "sale.order monetary JSON types", rpc001OrderFields, godoOrder, odooOrder)

		restOrder := h.readGodoRESTRecord(t, "sale.order", godoOrderID)
		assertNumberJSONTypes(t, "godo REST", rpc001OrderFields, restOrder)
	})
}
