package compatdiff

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestSaleOrderLineQtyDeliveredMethodDifferential covers APP-SALE-001d, the
// stored sale.order.line.qty_delivered_method selector the reference declares
// and godo previously implemented only implicitly.
//
// The reference (sale/models/sale_order_line.py) declares
// qty_delivered_method as a stored selection whose registered values are
// exactly manual/Manual, analytic/Analytic From Expenses, stock_move/Stock
// Moves and milestones/Milestones; the base compute assigns 'analytic' to a
// consu product carrying an expense_policy and 'manual' otherwise, while
// sale_stock overrides it to assign 'stock_move' to a line that is not an
// expense whose product type is 'consu'. godo has no expense policy and no
// milestones, so only the stock_move and manual branches are implemented: a
// line godo delivers through stock moves (product type other than 'service')
// is 'stock_move' and every other line is 'manual'. The analytic and
// milestones selection values are stored for surface parity but deliberately
// never assigned.
//
// The test first pins the reference field surface (type, string, store,
// readonly and the full ordered selection list), requires godo's surface to
// match it, then creates a storable-product line and a service-product line on
// each side and compares the value each system assigns.
func TestSaleOrderLineQtyDeliveredMethodDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.order.line") || !h.godoHasModel(t, "sale.order") {
		t.Skip("godo does not expose sale.order / sale.order.line; skipping qty_delivered_method differential")
	}

	selectionPairs := func(def map[string]interface{}) [][2]string {
		raw, ok := def["selection"].([]interface{})
		if !ok {
			return nil
		}
		pairs := make([][2]string, 0, len(raw))
		for _, item := range raw {
			pair, ok := item.([]interface{})
			if !ok || len(pair) != 2 {
				continue
			}
			value, _ := pair[0].(string)
			label, _ := pair[1].(string)
			pairs = append(pairs, [2]string{value, label})
		}
		return pairs
	}
	fieldsGet := func(side string) map[string]interface{} {
		t.Helper()
		result := h.callModelRPC(t, side, "sale.order.line", "fields_get", []interface{}{
			[]interface{}{"qty_delivered_method"},
			[]interface{}{"type", "string", "store", "readonly", "selection"},
		})
		all, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s sale.order.line.fields_get returned %T, want an object keyed by field name", side, result)
		}
		def, ok := all["qty_delivered_method"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s sale.order.line has no qty_delivered_method field: %v", side, all)
		}
		return def
	}

	refField := fieldsGet("reference")
	godoField := fieldsGet("godo")

	// Pin the reference definition this test was written against so a change
	// in the shared pinned database is reported as drift rather than absorbed.
	if refField["type"] != "selection" || refField["store"] != true || refField["readonly"] != true {
		t.Errorf("pinned reference qty_delivered_method changed: type=%v store=%v readonly=%v, want selection/true/true",
			refField["type"], refField["store"], refField["readonly"])
	}
	if refField["string"] != "Method to update delivered qty" {
		t.Errorf("pinned reference qty_delivered_method string changed: %v", refField["string"])
	}
	wantSelection := [][2]string{
		{"manual", "Manual"},
		{"analytic", "Analytic From Expenses"},
		{"stock_move", "Stock Moves"},
		{"milestones", "Milestones"},
	}
	refSelection := selectionPairs(refField)
	if !reflect.DeepEqual(refSelection, wantSelection) {
		t.Errorf("pinned reference qty_delivered_method selection changed:\n got %v\n want %v", refSelection, wantSelection)
	}
	if !reflect.DeepEqual(selectionPairs(godoField), refSelection) {
		t.Errorf("qty_delivered_method selection diverges:\n godo      = %v\n reference = %v",
			selectionPairs(godoField), refSelection)
	}
	for _, attr := range []string{"type", "string", "store", "readonly"} {
		if godoField[attr] != refField[attr] {
			t.Errorf("qty_delivered_method %s diverges: godo=%v reference=%v", attr, godoField[attr], refField[attr])
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-QtyDeliveredMethod-Customer-%s", seedPrefix, suffix)
	storableName := fmt.Sprintf("%s-QtyDeliveredMethod-Storable-%s", seedPrefix, suffix)
	serviceName := fmt.Sprintf("%s-QtyDeliveredMethod-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gStorable, gService, gOrder, gStorableLine, gServiceLine int64
		oPartner, oStorable, oService, oOrder, oStorableLine, oServiceLine int64
	)
	t.Cleanup(func() {
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gStorableLine}, {"sale.order.line", gServiceLine},
			{"sale.order", gOrder},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", oStorableLine}, {"sale.order.line", oServiceLine},
			{"sale.order", oOrder},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "reference", record.model, record.id)
			}
		}
		for _, id := range []int64{gStorable, gService} {
			if id != 0 {
				h.deleteModelRPC(t, "godo", "product.product", id)
			}
		}
		for _, id := range []int64{oStorable, oService} {
			if id != 0 {
				h.deleteModelRPC(t, "reference", "product.product", id)
			}
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
	})

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gStorable = h.createModelRPC(t, "godo", "product.product",
		map[string]interface{}{"name": storableName, "type": "consu", "is_storable": true})
	oStorable = h.createModelRPC(t, "reference", "product.product",
		map[string]interface{}{"name": storableName, "type": "consu", "is_storable": true})
	gService = h.createModelRPC(t, "godo", "product.product",
		map[string]interface{}{"name": serviceName, "type": "service"})
	oService = h.createModelRPC(t, "reference", "product.product",
		map[string]interface{}{"name": serviceName, "type": "service"})

	gOrder = h.createModelRPC(t, "godo", "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.createModelRPC(t, "reference", "sale.order", map[string]interface{}{"partner_id": oPartner})
	gStorableLine = h.createModelRPC(t, "godo", "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gStorable, "product_uom_qty": 3.0,
	})
	oStorableLine = h.createModelRPC(t, "reference", "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oStorable, "product_uom_qty": 3.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gServiceLine = h.createModelRPC(t, "godo", "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gService, "product_uom_qty": 1.0,
	})
	oServiceLine = h.createModelRPC(t, "reference", "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oService, "product_uom_qty": 1.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})

	method := func(side string, id int64) string {
		t.Helper()
		record := h.readModelRPC(t, side, "sale.order.line", id, []interface{}{"qty_delivered_method"})
		value, _ := record["qty_delivered_method"].(string)
		return value
	}
	gStorableMethod := method("godo", gStorableLine)
	oStorableMethod := method("reference", oStorableLine)
	gServiceMethod := method("godo", gServiceLine)
	oServiceMethod := method("reference", oServiceLine)

	if oStorableMethod != "stock_move" {
		t.Errorf("pinned reference assigns a storable line %q, want stock_move", oStorableMethod)
	}
	if oServiceMethod != "manual" {
		t.Errorf("pinned reference assigns a service line %q, want manual", oServiceMethod)
	}
	if gStorableMethod != oStorableMethod {
		t.Errorf("storable line qty_delivered_method diverges: godo=%q reference=%q", gStorableMethod, oStorableMethod)
	}
	if gServiceMethod != oServiceMethod {
		t.Errorf("service line qty_delivered_method diverges: godo=%q reference=%q", gServiceMethod, oServiceMethod)
	}
}
