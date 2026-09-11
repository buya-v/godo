package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Differential check for APP-SALE-001: a sale.order.line created with only
// order_id, product_id, product_uom_qty and price_unit must succeed on both
// systems and carry the product's display name. The reference derives it in
// _compute_name; godo's sale_order_line.name is NOT NULL, so before the
// create-defaults hook the same create failed there with SQLSTATE 23502.
//
// The sales and product modules are installed in the reference database named
// by ODOO_REFERENCE_APPS_DB (default godo_ref_apps), not the default
// ODOO_REFERENCE_DB (godo_ref), so the test skips with a clear message when
// that database lacks the models rather than reporting a false divergence.
func TestSaleOrderLineNameDefaultDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping sale differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order.line", "fields_get",
		[]interface{}{[]interface{}{"name"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order.line model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := "ZQ7Sale-Customer-" + suffix
	productName := "ZQ7Sale-Product-" + suffix
	productCode := "ZQ7SALE" + suffix

	var gLine, gOrder, gProduct, gPartner int64
	var oLine, oOrder, oProduct, oPartner int64
	var gDescLine, gDescProduct int64
	var oDescLine, oDescProduct int64
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a
		// fresh one to actually remove the seeded records.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gDescLine}, {"product.product", gDescProduct},
			{"sale.order.line", gLine}, {"sale.order", gOrder},
			{"product.product", gProduct}, {"res.partner", gPartner},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", oDescLine}, {"product.product", oDescProduct},
			{"sale.order.line", oLine}, {"sale.order", oOrder},
			{"product.product", oProduct}, {"res.partner", oPartner},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	// Seed the same customer and product shape on both systems. The default
	// code makes the expected display name "[CODE] Name" on both sides.
	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})

	productValues := map[string]interface{}{"name": productName, "default_code": productCode}
	gProduct = h.godoCreateModel(t, "product.product", productValues)
	oProduct = h.odooCreateModel(t, "product.product", productValues)

	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"name": "SO-" + suffix, "partner_id": gPartner,
	})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})

	// The capability under test: no name in the payload.
	lineValues := map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct,
		"product_uom_qty": 1.0, "price_unit": 5.0,
	}
	gLine = h.godoCreateModel(t, "sale.order.line", lineValues)

	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct,
		"product_uom_qty": 1.0, "price_unit": 5.0,
	})

	godoName := h.godoLineName(t, gLine)
	odooName := h.odooLineName(t, oLine)

	want := fmt.Sprintf("[%s] %s", productCode, productName)
	if godoName != want {
		t.Errorf("godo line name = %q, want %q", godoName, want)
	}
	if odooName != want {
		t.Errorf("reference line name = %q, want %q", odooName, want)
	}
	if godoName != odooName {
		t.Errorf("line name diverges: godo %q != reference %q", godoName, odooName)
	}

	// A product that carries description_sale: the reference's
	// get_product_multiline_description_sale appends it after a newline, so the
	// line name must be "display_name\ndescription_sale" on both systems.
	descProductName := "ZQ7Sale-Described-" + suffix
	descProductCode := "ZQ7SALEDESC" + suffix
	descText := "Described sales copy " + suffix
	descValues := map[string]interface{}{
		"name":             descProductName,
		"default_code":     descProductCode,
		"description_sale": descText,
	}
	gDescProduct = h.godoCreateModel(t, "product.product", descValues)
	oDescProduct = h.odooCreateModel(t, "product.product", descValues)

	gDescLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gDescProduct,
		"product_uom_qty": 1.0, "price_unit": 5.0,
	})
	oDescLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oDescProduct,
		"product_uom_qty": 1.0, "price_unit": 5.0,
	})

	godoDescName := h.godoLineName(t, gDescLine)
	odooDescName := h.odooLineName(t, oDescLine)

	descWant := fmt.Sprintf("[%s] %s\n%s", descProductCode, descProductName, descText)
	if godoDescName != descWant {
		t.Errorf("godo described line name = %q, want %q", godoDescName, descWant)
	}
	if odooDescName != descWant {
		t.Errorf("reference described line name = %q, want %q", odooDescName, descWant)
	}
	if godoDescName != odooDescName {
		t.Errorf("described line name diverges: godo %q != reference %q", godoDescName, odooDescName)
	}
}

func (h *diffHarness) godoCreateModel(t *testing.T, model string, values map[string]interface{}) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model, values, &out); err != nil {
		t.Fatalf("godo create %s %v failed: %v", model, values, err)
	}
	if out.ID == 0 {
		t.Fatalf("godo create %s %v returned no id", model, values)
	}
	return out.ID
}

func (h *diffHarness) godoDeleteModel(t *testing.T, model string, id int64) {
	if err := h.godo.ModelRequest(h.ctx, http.MethodDelete,
		fmt.Sprintf("/api/v1/%s/%d", model, id), map[string]interface{}{}, nil); err != nil {
		h.logf("godo delete %s id %d failed: %v", model, id, err)
	}
}

func (h *diffHarness) godoLineName(t *testing.T, id int64) string {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", id}},
		"fields": []interface{}{"name"},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/sale.order.line/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read sale.order.line %d failed: %v", id, err)
	}
	if len(envelope.Records) != 1 {
		t.Fatalf("godo search_read sale.order.line %d returned %d rows, want 1", id, len(envelope.Records))
	}
	name, _ := envelope.Records[0]["name"].(string)
	return name
}

func (h *diffHarness) odooCreateModel(t *testing.T, model string, values map[string]interface{}) int64 {
	t.Helper()
	var id int64
	if err := h.odoo.ExecuteKW(h.ctx, model, "create", []interface{}{values}, nil, &id); err != nil {
		t.Fatalf("odoo create %s %v failed: %v", model, values, err)
	}
	return id
}

func (h *diffHarness) odooUnlinkModel(t *testing.T, model string, id int64) {
	if err := h.odoo.ExecuteKW(h.ctx, model, "unlink", []interface{}{[]interface{}{id}}, nil, nil); err != nil {
		h.logf("odoo unlink %s id %d failed: %v", model, id, err)
	}
}

func (h *diffHarness) odooLineName(t *testing.T, id int64) string {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "sale.order.line", "read",
		[]interface{}{[]interface{}{id}, []interface{}{"name"}}, nil, &rows); err != nil {
		t.Fatalf("odoo read sale.order.line %d failed: %v", id, err)
	}
	if len(rows) != 1 {
		t.Fatalf("odoo read sale.order.line %d returned %d rows, want 1", id, len(rows))
	}
	name, _ := rows[0]["name"].(string)
	return name
}
