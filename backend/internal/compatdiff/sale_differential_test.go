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
		if !h.odooRecordExists(model, id) {
			return // already gone; the failure was a harmless double cleanup
		}
		// A done transfer is the documented, immutable residue: Odoo refuses to
		// unlink it, every stock run leaves one, and the MATRIX row records it.
		// Report it as residue rather than letting it look cleaned up; any other
		// surviving row is an unexpected leak and must fail at the point it
		// happens instead of being logged and forgotten.
		if model == "stock.picking" && h.odooPickingState(id) == "done" {
			h.logf("reference unlink %s id %d refused because it is done; left as documented ZQ7 residue", model, id)
			return
		}
		h.reportReferenceCleanup(t, "reference unlink %s id %d failed and the row remains: %v", model, id, err)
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

// Differential check for VIEW-001: sale.order.validity_date is a stored,
// writable computed Date derived from the company's quotation_validity_days.
// The reference (_compute_validity_date) sets it to today + days when days > 0
// and False otherwise; the compute fires whenever company_id is set.
//
// godo has no create-time default for sale.order.company_id (the reference
// defaults it to env.company), so the test supplies an explicit company with
// the same quotation_validity_days value the reference's default company has.
// That isolates the compute rule under comparison from the missing default,
// which is recorded as a gap in the MATRIX row rather than papered over.
func TestSaleOrderValidityDateDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping validity_date differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	odooUID, err := h.odoo.Authenticate(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order", "fields_get",
		[]interface{}{[]interface{}{"validity_date"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}

	// The reference company the default create would pick.
	odooCompanyID := h.odooUserCompanyID(t, odooUID)
	odooDays := h.odooCompanyValidityDays(t, odooCompanyID)
	if odooDays <= 0 {
		t.Skipf("reference default company %d quotation_validity_days = %d; "+
			"the compute yields False when non-positive, which nothing to compare", odooCompanyID, odooDays)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := "ZQ7Validity-Customer-" + suffix

	var gCompany, gPartner, gOrder int64
	var oPartner, oOrder int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order", gOrder}, {"res.partner", gPartner}, {"res.company", gCompany},
		} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order", oOrder}, {"res.partner", oPartner},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	// Give godo the same company configuration the reference gets by default.
	gCompany = h.godoCreateModel(t, "res.company", map[string]interface{}{
		"name": "ZQ7Validity-Co-" + suffix, "quotation_validity_days": odooDays,
	})
	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})

	// No validity_date in either payload: the company-driven compute must fill
	// it in. date_order is pinned to the reference's zone-less form so the
	// datetime wire string is deterministic instead of each system's "now".
	pinnedDateTime := "2026-09-10 13:26:02"
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"name": "SO-" + suffix, "partner_id": gPartner, "company_id": gCompany,
		"date_order": pinnedDateTime,
	})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "date_order": pinnedDateTime,
	})

	// RPC-001: compare the exact strings JSON-RPC puts on the wire, before any
	// normalization. The reference answers a date as "YYYY-MM-DD" and a datetime
	// as a zone-less "YYYY-MM-DD HH:MM:SS" UTC timestamp.
	godoRecord := h.rpcReadFields(t, true, "sale.order", gOrder, "validity_date", "date_order")
	odooRecord := h.rpcReadFields(t, false, "sale.order", oOrder, "validity_date", "date_order")

	godoDate, _ := godoRecord["validity_date"].(string)
	odooDate, _ := odooRecord["validity_date"].(string)
	godoDateTime, _ := godoRecord["date_order"].(string)
	odooDateTime, _ := odooRecord["date_order"].(string)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	want := today.AddDate(0, 0, odooDays).Format("2006-01-02")

	if godoDate == "" {
		t.Errorf("godo sale.order %d validity_date is NULL; expected today + %d days", gOrder, odooDays)
	} else if godoDate != want {
		t.Errorf("godo validity_date = %q, want %q (today + odoo company days %d)", godoDate, want, odooDays)
	}
	if odooDate == "" {
		t.Errorf("reference sale.order %d validity_date is False; expected %q", oOrder, want)
	} else if odooDate != want {
		t.Errorf("reference validity_date = %q, want %q", odooDate, want)
	}
	if godoDate != odooDate {
		t.Errorf("validity_date diverges: godo %q != reference %q", godoDate, odooDate)
	}

	if godoDateTime != pinnedDateTime {
		t.Errorf("godo date_order = %q, want the zone-less reference form %q", godoDateTime, pinnedDateTime)
	}
	if odooDateTime != pinnedDateTime {
		t.Errorf("reference date_order = %q, want %q", odooDateTime, pinnedDateTime)
	}
	if godoDateTime != odooDateTime {
		t.Errorf("date_order diverges: godo %q != reference %q", godoDateTime, odooDateTime)
	}

	// The REST API and the React client parse ISO 8601, so the same fields must
	// still leave godo over REST as RFC 3339 timestamps.
	for _, field := range []string{"validity_date", "date_order"} {
		rest := h.godoReadDate(t, "sale.order", gOrder, field)
		if _, err := time.Parse(time.RFC3339, rest); err != nil {
			t.Errorf("REST %s = %q, want an RFC 3339 timestamp (REST must not change): %v", field, rest, err)
		}
	}
}

func (h *diffHarness) odooUserCompanyID(t *testing.T, uid int64) int64 {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "res.users", "read",
		[]interface{}{[]interface{}{uid}, []interface{}{"company_id"}}, nil, &rows); err != nil {
		t.Fatalf("odoo read res.users %d failed: %v", uid, err)
	}
	if len(rows) != 1 {
		t.Fatalf("odoo read res.users %d returned %d rows, want 1", uid, len(rows))
	}
	return many2oneID(t, rows[0]["company_id"])
}

func (h *diffHarness) odooCompanyValidityDays(t *testing.T, companyID int64) int {
	t.Helper()
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "res.company", "read",
		[]interface{}{[]interface{}{companyID}, []interface{}{"quotation_validity_days"}}, nil, &rows); err != nil {
		t.Fatalf("odoo read res.company %d failed: %v", companyID, err)
	}
	if len(rows) != 1 {
		t.Fatalf("odoo read res.company %d returned %d rows, want 1", companyID, len(rows))
	}
	switch v := rows[0]["quotation_validity_days"].(type) {
	case float64:
		return int(v)
	case int64:
		return int(v)
	case int:
		return v
	default:
		t.Fatalf("odoo res.company.quotation_validity_days has unexpected type %T", rows[0]["quotation_validity_days"])
		return 0
	}
}

func many2oneID(t *testing.T, value interface{}) int64 {
	t.Helper()
	switch v := value.(type) {
	case []interface{}:
		if len(v) == 0 {
			t.Fatalf("empty many2one value")
		}
		switch id := v[0].(type) {
		case float64:
			return int64(id)
		case int64:
			return id
		case int:
			return int64(id)
		}
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	t.Fatalf("unexpected many2one value %v (%T)", value, value)
	return 0
}

// godoReadDate reads one date/datetime field from godo over its REST API. REST
// intentionally keeps the RFC 3339 form the React client parses, so this helper
// is used to assert REST did not change, not to compare JSON-RPC wire strings.
func (h *diffHarness) godoReadDate(t *testing.T, model string, id int64, field string) string {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", id}},
		"fields": []interface{}{field},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read %s %d failed: %v", model, id, err)
	}
	if len(envelope.Records) != 1 {
		t.Fatalf("godo search_read %s %d returned %d rows, want 1", model, id, len(envelope.Records))
	}
	value, _ := envelope.Records[0][field].(string)
	return value
}

// rpcReadFields reads fields over JSON-RPC and returns the raw record so a
// caller can compare the exact strings each side puts on the wire. When godo is
// false the record comes from the pinned Odoo reference.
func (h *diffHarness) rpcReadFields(t *testing.T, godo bool, model string, id int64, fields ...string) map[string]interface{} {
	t.Helper()
	fieldList := make([]interface{}, len(fields))
	for i, field := range fields {
		fieldList[i] = field
	}
	args := []interface{}{[]interface{}{id}, fieldList}

	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if godo {
		result, class, err = h.godoExecuteKW(t, model, "read", args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, "read", args, nil)
	}
	if err != nil {
		t.Fatalf("read %s %d failed: %v", model, id, err)
	}
	if class != nil {
		t.Fatalf("read %s %d raised %s: %s", model, id, class.Name, class.Message)
	}
	rows, ok := result.([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("read %s %d returned %#v, want one record", model, id, result)
	}
	record, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("read %s %d record is %T, want an object", model, id, rows[0])
	}
	return record
}
