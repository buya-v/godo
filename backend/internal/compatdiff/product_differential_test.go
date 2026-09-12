package compatdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"testing"
	"time"
)

// Differential check for APP-SALE-001: a product.product created with only a
// name. In the pinned reference product.template.list_price declares
// default=1.0 and product.product inherits it (delegated through
// product_tmpl_id), so a bare create reads back list_price 1.0, while
// standard_price has no default and reads back 0.0. godo's own create-defaults
// hook must reproduce both.
//
// product.product lives in the reference database named by
// ODOO_REFERENCE_APPS_DB (default godo_ref_apps), so the test skips with a
// clear message when that database lacks the model rather than reporting a
// false divergence.
func TestProductListPriceDefaultDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping product differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
			"set ODOO_REFERENCE_APPS_DB to a database with the product module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "product.product", "fields_get",
		[]interface{}{[]interface{}{"list_price", "standard_price"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no product.product model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the product module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := seedPrefix + "-Price-Default-" + suffix
	var gProduct, oProduct int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if gProduct != 0 {
			h.godoDeleteModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
		}
	})

	// The capability under test: a create carrying only a name.
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": name})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name})

	gList, gStd := h.godoProductPrices(t, gProduct)
	oList, oStd := h.odooProductPrices(t, oProduct)

	t.Logf("list_price: godo %.4f, reference %.4f; standard_price: godo %.4f, reference %.4f",
		gList, oList, gStd, oStd)

	// The reference defaults are the contract, not whatever godo currently does.
	if math.Abs(oList-1.0) > 1e-9 {
		t.Errorf("reference list_price = %v, want 1.0 (product.template default)", oList)
	}
	if math.Abs(oStd-0.0) > 1e-9 {
		t.Errorf("reference standard_price = %v, want 0.0 (no reference default)", oStd)
	}
	if math.Abs(gList-oList) > 1e-9 {
		t.Errorf("list_price diverges: godo %v != reference %v", gList, oList)
	}
	if math.Abs(gStd-oStd) > 1e-9 {
		t.Errorf("standard_price diverges: godo %v != reference %v", gStd, oStd)
	}
}

// numericFrom decodes a JSON-decoded value as a float64 and reports whether it
// was a JSON number. A quoted numeric string (the pre-RPC-001 godo shape) is
// rejected so this test also guards the JSON scalar type the reference emits.
func numericFrom(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		parsed, err := v.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func (h *diffHarness) godoProductPrices(t *testing.T, id int64) (float64, float64) {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", id}},
		"fields": []interface{}{"list_price", "standard_price"},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/product.product/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read product.product %d failed: %v", id, err)
	}
	if len(envelope.Records) != 1 {
		t.Fatalf("godo search_read product.product %d returned %d rows, want 1", id, len(envelope.Records))
	}
	return numericPair(t, "godo", envelope.Records[0])
}

func (h *diffHarness) odooProductPrices(t *testing.T, id int64) (float64, float64) {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "product.product", "read",
		[]interface{}{[]interface{}{id}, []interface{}{"list_price", "standard_price"}}, nil, &rows); err != nil {
		t.Fatalf("reference read product.product %d failed: %v", id, err)
	}
	if len(rows) != 1 {
		t.Fatalf("reference read product.product %d returned %d rows, want 1", id, len(rows))
	}
	return numericPair(t, "reference", rows[0])
}

func numericPair(t *testing.T, side string, record map[string]interface{}) (float64, float64) {
	t.Helper()
	list, ok := numericFrom(record["list_price"])
	if !ok {
		t.Fatalf("%s list_price is %T (%v), want a JSON number", side, record["list_price"], record["list_price"])
	}
	std, ok := numericFrom(record["standard_price"])
	if !ok {
		t.Fatalf("%s standard_price is %T (%v), want a JSON number", side, record["standard_price"], record["standard_price"])
	}
	return list, std
}

// Differential check for APP-STOCK-001: product.product.is_storable. The
// reference declares it on product.template as a stored boolean (default False)
// whose _compute_is_storable resets it to False whenever type leaves 'consu',
// while any other write leaves it alone. godo's product.product is flat, so the
// column + the type-change reset are the model's equivalent; this test reads
// both fields back through each system's own API after each write and asserts
// they stay equal.
func TestProductIsStorableDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping is_storable differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
			"set ODOO_REFERENCE_APPS_DB to a database with the product module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "product.product", "fields_get",
		[]interface{}{[]interface{}{"is_storable"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no product.product model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the product module installed", refDB, err)
	}
	if _, ok := fieldInfo["is_storable"]; !ok {
		t.Skip("reference product.product has no is_storable field; skipping")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := seedPrefix + "-IsStorable-" + suffix
	var gProduct, oProduct int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if gProduct != 0 {
			h.godoDeleteModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
		}
	})

	godoWrite := func(values map[string]interface{}) {
		t.Helper()
		if err := h.godo.ModelRequest(h.ctx, http.MethodPut,
			fmt.Sprintf("/api/v1/product.product/%d", gProduct), values, nil); err != nil {
			t.Fatalf("godo write product.product %d %v failed: %v", gProduct, values, err)
		}
	}
	odooWrite := func(values map[string]interface{}) {
		t.Helper()
		if err := h.odoo.ExecuteKW(h.ctx, "product.product", "write",
			[]interface{}{[]interface{}{oProduct}, values}, nil, nil); err != nil {
			t.Fatalf("reference write product.product %d %v failed: %v", oProduct, values, err)
		}
	}
	compare := func(step string) {
		t.Helper()
		g := h.godoReadFields(t, "product.product", gProduct, []interface{}{"type", "is_storable"})
		o := h.odooReadFields(t, "product.product", oProduct, []interface{}{"type", "is_storable"})
		t.Logf("%s: godo type=%v is_storable=%v; reference type=%v is_storable=%v",
			step, g["type"], g["is_storable"], o["type"], o["is_storable"])
		if g["type"] != o["type"] {
			t.Errorf("%s: type diverges: godo %v != reference %v", step, g["type"], o["type"])
		}
		if g["is_storable"] != o["is_storable"] {
			t.Errorf("%s: is_storable diverges: godo %v != reference %v",
				step, g["is_storable"], o["is_storable"])
		}
	}

	// A create carrying only a name: both systems default to consu/false.
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": name})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": name})
	compare("bare create")

	// An explicit true is kept while type stays consu, and an unrelated write
	// must not clobber it.
	godoWrite(map[string]interface{}{"is_storable": true})
	odooWrite(map[string]interface{}{"is_storable": true})
	compare("is_storable=true on consu")

	godoWrite(map[string]interface{}{"name": name + "-renamed"})
	odooWrite(map[string]interface{}{"name": name + "-renamed"})
	compare("unrelated write")

	// Leaving consu resets the stored value to false.
	godoWrite(map[string]interface{}{"type": "service"})
	odooWrite(map[string]interface{}{"type": "service"})
	compare("type=service")

	// The field remains writable after the reset.
	godoWrite(map[string]interface{}{"is_storable": true})
	odooWrite(map[string]interface{}{"is_storable": true})
	compare("is_storable=true on service")

	// Coming back to consu does not restore or reset anything.
	godoWrite(map[string]interface{}{"type": "consu"})
	odooWrite(map[string]interface{}{"type": "consu"})
	compare("type=consu")
}
