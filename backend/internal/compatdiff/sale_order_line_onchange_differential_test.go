package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// Differential check for WEB-002: sale.order.line's product_id onchange.
//
// The pinned reference computes three fields when product_id changes on a line
// that carries its order: name (the product's display label, with
// description_sale appended on a new line when set), product_uom (the
// product's uom_id) and price_unit (the product's list_price -- the default
// pricelist without rules charges exactly that, confirmed by probing the
// reference). A fields_spec naming exactly those fields returns exactly those
// three; the reference also answers tax_id when its spec asks for it, but
// account.tax is undecided in godo so the extra key is recorded in the
// MATRIX row rather than asserted here.
//
// Both systems use their own product.uom, product.product, res.partner and
// sale.order records, all named with the shared ZQ7 seed prefix and deleted
// here (orders before products before partners).
func TestSaleOrderLineProductOnchangeDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping sale.order.line onchange differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sale module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order.line", "fields_get",
		[]interface{}{[]interface{}{"product_id"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order.line model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sale module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var gPartner, oPartner, gProduct, oProduct, gOrder, oOrder int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if gOrder != 0 {
			h.godoDeleteModel(t, "sale.order", gOrder)
		}
		if oOrder != 0 {
			h.odooUnlinkModel(t, "sale.order", oOrder)
		}
		if gProduct != 0 {
			h.godoDeleteModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.godoDeleteModel(t, "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.odooUnlinkModel(t, "res.partner", oPartner)
		}
	})

	gUom := firstUomID(t, h, "godo")
	oUom := firstUomID(t, h, "odoo")

	partnerName := seedPrefix + "-SOLOnchange-" + suffix
	gPartner = h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": partnerName})
	oPartner = h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": partnerName})

	productName := seedPrefix + "-SOLOnchange-Product-" + suffix
	defaultCode := "ZQ7SOL" + suffix
	description := "Sale desc line"
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{
		"name": productName, "default_code": defaultCode, "type": "service",
		"list_price": 42.5, "description_sale": description, "uom_id": gUom,
	})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{
		"name": productName, "default_code": defaultCode, "type": "service",
		"list_price": 42.5, "description_sale": description, "uom_id": oUom,
	})

	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": gPartner, "name": seedPrefix + "-SOLOnchange-Order-" + suffix,
	})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "name": seedPrefix + "-SOLOnchange-Order-" + suffix,
	})

	spec := map[string]interface{}{
		"product_id": map[string]interface{}{}, "name": map[string]interface{}{},
		"product_uom": map[string]interface{}{}, "price_unit": map[string]interface{}{},
	}
	godoArgs := []interface{}{
		[]interface{}{}, map[string]interface{}{"product_id": gProduct, "order_id": gOrder},
		[]interface{}{"product_id"}, spec,
	}
	odooArgs := []interface{}{
		[]interface{}{}, map[string]interface{}{"product_id": oProduct, "order_id": oOrder},
		[]interface{}{"product_id"}, spec,
	}

	godoResult, err := h.godoRPC(t, "sale.order.line", "onchange", godoArgs, nil)
	if err != nil {
		t.Fatalf("godo onchange: %v", err)
	}
	var odooResult interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "sale.order.line", "onchange", odooArgs, nil, &odooResult); err != nil {
		t.Fatalf("odoo onchange: %v", err)
	}

	// Pin the reference's semantics explicitly so a shared wrong value cannot
	// pass as "equivalent".
	wantName := "[" + defaultCode + "] " + productName + "\n" + description
	gValue := onchangeResultValue(t, godoResult)
	oValue := onchangeResultValue(t, odooResult)
	assertOnchangeValue(t, "reference", oValue, wantName, oUom, 42.5)
	assertOnchangeValue(t, "godo", gValue, wantName, gUom, 42.5)

	compareLifecycle(t, "sale-order-line-product-onchange", godoResult, odooResult)
}

// firstUomID reads the id both systems assign their seeded "Units" unit of
// measure. Odoo 18 renamed the model to uom.uom while godo still registers
// product.uom, so the model name differs per side; searching by name avoids
// the empty-domain ordering difference that otherwise picks unrelated units.
func firstUomID(t *testing.T, h *diffHarness, side string) int64 {
	t.Helper()
	model := "product.uom"
	if side != "godo" {
		model = "uom.uom"
	}
	raw := h.callModelRPC(t, side, model, "search", []interface{}{[]interface{}{[]interface{}{"name", "=", "Units"}}})
	ids, ok := raw.([]interface{})
	if !ok || len(ids) == 0 {
		t.Fatalf("%s %s search by name: %v", side, model, raw)
	}
	return asInt64(ids[0])
}

// onchangeResultValue extracts the "value" map from an onchange envelope.
func onchangeResultValue(t *testing.T, result interface{}) map[string]interface{} {
	t.Helper()
	envelope, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("onchange result is %T, want object", result)
	}
	value, ok := envelope["value"].(map[string]interface{})
	if !ok {
		t.Fatalf("onchange result has no value object: %v", result)
	}
	return value
}

// assertOnchangeValue checks the three fields WEB-002 pins on one side.
func assertOnchangeValue(t *testing.T, side string, value map[string]interface{}, wantName string, wantUom int64, wantPrice float64) {
	t.Helper()
	if got, _ := value["name"].(string); got != wantName {
		t.Errorf("%s name = %q, want %q", side, got, wantName)
	}
	if got, ok := value["product_uom"].(float64); !ok || int64(got) != wantUom {
		t.Errorf("%s product_uom = %v, want %d", side, value["product_uom"], wantUom)
	}
	if got, ok := value["price_unit"].(float64); !ok || got != wantPrice {
		t.Errorf("%s price_unit = %v, want %v", side, value["price_unit"], wantPrice)
	}
}
