package compatdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Differential check for APP-SALE-001's quotation-to-order lifecycle: a
// two-line quotation is created on godo and on the pinned Odoo reference,
// confirmed, cancelled and unlinked, and each step is compared. The steps
// covered here are state, the order-name sequence form, amount_total, the
// date_order handling around action_confirm, and the unlink rules (a draft is
// deletable, a confirmed order is not).
//
// The products are services (type "service"), which is the reference's only
// product type whose confirmation creates no stock picking or move. A
// non-storable consumable still launches a WH/OUT delivery in this reference,
// and its moves outlive the order and block product cleanup.
//
// The order name itself is not compared literally: godo prefixes the sequence
// with "SO" where the reference uses "S", so only the form
// (letters + five zero-padded digits) is required to match. That literal
// prefix difference is logged as a recorded divergence rather than fixed
// here.
//
// The sales and product modules live in the reference database named by
// ODOO_REFERENCE_APPS_DB (default godo_ref_apps), not the default
// ODOO_REFERENCE_DB (godo_ref), so the test skips with a clear message when
// that database lacks the models rather than reporting a false divergence.
func TestSaleLifecycleDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping sale lifecycle differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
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
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "sale.order.line", "fields_get",
		[]interface{}{[]interface{}{"name"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no sale.order.line model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales module installed", refDB, err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := "ZQ7Life-Customer-" + suffix

	var (
		gPartner, gProduct, gOrder, gLineA, gLineB int64
		oPartner, oProduct, oOrder, oLineA, oLineB int64
		gDraftOrder, oDraftOrder                   int64
		gDraftLine, oDraftLine                     int64
	)
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the seeded records.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		// A confirmed order cannot be unlinked (on either side) until it is
		// cancelled, so cancel whatever is still open before deleting.
		for _, id := range []int64{gOrder, gDraftOrder} {
			if id != 0 {
				h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}}, nil)
			}
		}
		for _, id := range []int64{oOrder, oDraftOrder} {
			if id != 0 {
				h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}}, nil)
			}
		}

		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gLineA}, {"sale.order.line", gLineB}, {"sale.order.line", gDraftLine},
			{"sale.order", gOrder}, {"sale.order", gDraftOrder},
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
			{"sale.order.line", oLineA}, {"sale.order.line", oLineB}, {"sale.order.line", oDraftLine},
			{"sale.order", oOrder}, {"sale.order", oDraftOrder},
			{"product.product", oProduct}, {"res.partner", oPartner},
		} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
	})

	pinnedDate := "2026-09-10 13:26:02"

	// Seed the same customer and consumable product shape on both systems.
	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})

	// A service product keeps this lifecycle free of stock side effects. A
	// non-storable consumable does not: confirming an order for a "consu"
	// product with is_storable=false still launches a WH/OUT delivery in the
	// pinned reference (verified), whose moves outlive the order and block the
	// product unlink. Service is the reference's type that creates no delivery.
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{
		"name": customer + "-Product", "default_code": "ZQ7LIFE" + suffix,
		"type": "service",
	})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{
		"name": customer + "-Product", "default_code": "ZQ7LIFE" + suffix,
		"type": "service",
	})

	// Quotation with two lines, name omitted so each system's sequence names it.
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": gPartner, "date_order": pinnedDate,
	})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{
		"partner_id": oPartner, "date_order": pinnedDate,
	})

	gLineA = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 5.0,
	})
	gLineB = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 3.0,
	})
	// The reference's default product tax adds 15% to amount_total, which godo
	// cannot express (no account.tax model). Clear the line tax so the
	// comparison isolates the order arithmetic both systems share. Odoo 18
	// names the line field tax_id (not taxes_id).
	noReferenceTax := []interface{}{[]interface{}{6, 0, []interface{}{}}}
	oLineA = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 5.0,
		"tax_id": noReferenceTax,
	})
	oLineB = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 3.0,
		"tax_id": noReferenceTax,
	})

	// --- Step 1: draft quotation -----------------------------------------
	orderFields := []string{"state", "name", "amount_total", "date_order"}
	gBefore := h.rpcReadFields(t, true, "sale.order", gOrder, orderFields...)
	oBefore := h.rpcReadFields(t, false, "sale.order", oOrder, orderFields...)

	h.compareStringField(t, "draft state", gBefore["state"], oBefore["state"])
	if got, _ := gBefore["state"].(string); got != "draft" {
		t.Errorf("godo draft state = %q, want %q", got, "draft")
	}
	h.compareNumericField(t, "draft amount_total", gBefore["amount_total"], oBefore["amount_total"])
	h.compareOrderNameForm(t, gBefore["name"], oBefore["name"])
	h.compareStringField(t, "draft date_order (explicit)", gBefore["date_order"], oBefore["date_order"])
	if got, _ := gBefore["date_order"].(string); got != pinnedDate {
		t.Errorf("godo kept date_order = %q before confirm, want the explicit %q", got, pinnedDate)
	}

	// --- Step 2: action_confirm ------------------------------------------
	h.godoConfirm(t, gOrder)
	h.odooConfirm(t, oOrder)

	gAfter := h.rpcReadFields(t, true, "sale.order", gOrder, orderFields...)
	oAfter := h.rpcReadFields(t, false, "sale.order", oOrder, orderFields...)

	h.compareStringField(t, "confirmed state", gAfter["state"], oAfter["state"])
	if got, _ := gAfter["state"].(string); got != "sale" {
		t.Errorf("godo confirmed state = %q, want %q", got, "sale")
	}
	h.compareNumericField(t, "confirmed amount_total", gAfter["amount_total"], oAfter["amount_total"])
	h.compareOrderNameForm(t, gAfter["name"], oAfter["name"])

	// The reference rewrites date_order to the confirmation time
	// (_prepare_confirmation_values); the value must move off the create-time
	// pin on both sides, and land near now on both sides.
	gConfirmDate, _ := gAfter["date_order"].(string)
	oConfirmDate, _ := oAfter["date_order"].(string)
	if gConfirmDate == pinnedDate {
		t.Errorf("godo date_order stayed at the create-time pin %q after confirm; "+
			"the reference resets it to the confirmation time", pinnedDate)
	}
	if oConfirmDate == pinnedDate {
		t.Fatalf("reference date_order stayed at the create-time pin %q after confirm", pinnedDate)
	}
	if gConfirmDate != "" && oConfirmDate != "" {
		gTime, gErr := time.Parse("2006-01-02 15:04:05", gConfirmDate)
		oTime, oErr := time.Parse("2006-01-02 15:04:05", oConfirmDate)
		if gErr != nil {
			t.Errorf("godo confirmed date_order = %q, not a zone-less datetime: %v", gConfirmDate, gErr)
		}
		if oErr != nil {
			t.Errorf("reference confirmed date_order = %q, not a zone-less datetime: %v", oConfirmDate, oErr)
		}
		now := time.Now().UTC()
		if gErr == nil && gTime.Sub(now).Abs() > 10*time.Minute {
			t.Errorf("godo confirmed date_order = %q is not the confirmation time (now %q)",
				gConfirmDate, now.Format("2006-01-02 15:04:05"))
		}
		if oErr == nil && oTime.Sub(now).Abs() > 10*time.Minute {
			t.Errorf("reference confirmed date_order = %q is not the confirmation time (now %q)",
				oConfirmDate, now.Format("2006-01-02 15:04:05"))
		}
	}

	// --- Step 3: unlink a confirmed order is refused ----------------------
	_, gClass, gErr := h.godoExecuteKW(t, "sale.order", "unlink", []interface{}{[]interface{}{gOrder}}, nil)
	_, oClass, oErr := h.odooExecuteKW(t, "sale.order", "unlink", []interface{}{[]interface{}{oOrder}}, nil)
	if gErr != nil {
		t.Fatalf("godo unlink of a confirmed order failed at the transport level: %v", gErr)
	}
	if oErr != nil {
		t.Fatalf("reference unlink of a confirmed order failed at the transport level: %v", oErr)
	}
	if oClass == nil {
		t.Fatalf("reference unlinked a confirmed order instead of refusing it")
	}
	if gClass == nil {
		t.Errorf("godo unlinked a confirmed order; the reference refuses with %s", oClass.Name)
	} else {
		if gClass.Name != oClass.Name {
			t.Errorf("confirmed-order unlink error class diverges: godo %q != reference %q",
				gClass.Name, oClass.Name)
		} else {
			t.Logf("equivalent: both refuse to unlink a confirmed order with %s", gClass.Name)
		}
	}
	if h.godoRecordCount(t, "sale.order", gOrder) != 1 {
		t.Errorf("godo order %d did not survive the refused unlink", gOrder)
	}
	if h.odooRecordCount(t, "sale.order", oOrder) != 1 {
		t.Errorf("reference order %d did not survive the refused unlink", oOrder)
	}

	// --- Step 4: action_cancel then unlink succeeds ------------------------
	// godo's action_cancel writes state=cancel directly. Odoo 18's returns the
	// sale.order.cancel wizard instead; the state write lives in the wizard's
	// action_cancel, reached with disable_cancel_warning. Record the surface
	// divergence, then perform the same state write on the reference so the
	// lifecycle can continue to the cancel + unlink checks below.
	gCancelResult, _, gCancelErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{gOrder}}, nil)
	if gCancelErr != nil {
		t.Fatalf("godo action_cancel failed at the transport level: %v", gCancelErr)
	}
	oCancelResult, oCancelClass, oCancelErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oOrder}}, nil)
	if oCancelErr != nil {
		t.Fatalf("reference action_cancel failed at the transport level: %v", oCancelErr)
	}
	if oCancelClass != nil {
		t.Fatalf("reference action_cancel raised %s: %s", oCancelClass.Name, oCancelClass.Message)
	}
	if wizard, ok := oCancelResult.(map[string]interface{}); ok && wizard["res_model"] == "sale.order.cancel" {
		t.Logf("divergent: godo action_cancel writes state=cancel directly (returned %v); "+
			"the reference returns the sale.order.cancel wizard -- recorded, not fixed", gCancelResult)
	} else {
		t.Logf("note: reference action_cancel returned %#v (no cancel wizard)", oCancelResult)
	}
	if err := h.odoo.ExecuteKW(h.ctx, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}, nil); err != nil {
		t.Fatalf("reference action_cancel through the cancel-wizard write failed: %v", err)
	}

	gCancelled := h.rpcReadFields(t, true, "sale.order", gOrder, "state")
	oCancelled := h.rpcReadFields(t, false, "sale.order", oOrder, "state")
	h.compareStringField(t, "cancelled state", gCancelled["state"], oCancelled["state"])
	if got, _ := gCancelled["state"].(string); got != "cancel" {
		t.Errorf("godo cancelled state = %q, want %q", got, "cancel")
	}

	h.godoUnlinkOrder(t, gOrder)
	h.odooUnlinkOrder(t, oOrder)
	if h.godoRecordCount(t, "sale.order", gOrder) != 0 {
		t.Errorf("godo order %d still exists after cancel + unlink", gOrder)
	}
	if h.odooRecordCount(t, "sale.order", oOrder) != 0 {
		t.Errorf("reference order %d still exists after cancel + unlink", oOrder)
	}
	// Both systems cascade the lines with the order; clear the ids so cleanup
	// does not re-report records that are already gone.
	gLineA, gLineB, oLineA, oLineB = 0, 0, 0, 0
	gOrder, oOrder = 0, 0

	// --- Step 5: a draft order can be unlinked on both sides ---------------
	gDraftOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oDraftOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gDraftLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gDraftOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})
	oDraftLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oDraftOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})

	h.godoUnlinkOrder(t, gDraftOrder)
	h.odooUnlinkOrder(t, oDraftOrder)
	if h.godoRecordCount(t, "sale.order", gDraftOrder) != 0 {
		t.Errorf("godo draft order %d still exists after unlink", gDraftOrder)
	}
	if h.odooRecordCount(t, "sale.order", oDraftOrder) != 0 {
		t.Errorf("reference draft order %d still exists after unlink", oDraftOrder)
	}
	gDraftLine, oDraftLine, gDraftOrder, oDraftOrder = 0, 0, 0, 0
	t.Logf("equivalent: godo matches the pinned Odoo reference for the quotation lifecycle")
}

var saleOrderNameForm = regexp.MustCompile(`^([A-Z]+)([0-9]{5})$`)

// compareOrderNameForm compares only the sequence form, not the literal name:
// godo prefixes with "SO" and the reference with "S", which is a recorded
// divergence. Both must be letters followed by five zero-padded digits.
func (h *diffHarness) compareOrderNameForm(t *testing.T, godoName, odooName interface{}) {
	t.Helper()
	g, _ := godoName.(string)
	o, _ := odooName.(string)
	gm := saleOrderNameForm.FindStringSubmatch(g)
	om := saleOrderNameForm.FindStringSubmatch(o)
	if gm == nil {
		t.Errorf("godo order name %q is not <letters><5 digits>", g)
	}
	if om == nil {
		t.Errorf("reference order name %q is not <letters><5 digits>", o)
	}
	if gm != nil && om != nil && gm[1] != om[1] {
		h.logf("divergent: order name prefix godo %q vs reference %q (same form: %s) -- recorded, not fixed",
			gm[1], om[1], g)
	}
}

func (h *diffHarness) compareStringField(t *testing.T, label string, godoValue, odooValue interface{}) {
	t.Helper()
	g, _ := godoValue.(string)
	o, _ := odooValue.(string)
	if g != o {
		t.Errorf("%s diverges: godo %q != reference %q", label, g, o)
		return
	}
	h.logf("equivalent: %s = %q on both systems", label, g)
}

func (h *diffHarness) compareNumericField(t *testing.T, label string, godoValue, odooValue interface{}) {
	t.Helper()
	g := mustFloat(t, godoValue)
	o := mustFloat(t, odooValue)
	if g != o {
		t.Errorf("%s diverges: godo %v != reference %v", label, godoValue, odooValue)
		return
	}
	h.logf("equivalent: %s = %v on both systems", label, g)
}

// mustFloat accepts the number shapes JSON-RPC can put on the wire. godo
// returns NUMERIC fields as strings while the reference returns JSON numbers;
// that wire-type difference is recorded separately in the MATRIX row and must
// not mask a value comparison here.
func mustFloat(t *testing.T, value interface{}) float64 {
	t.Helper()
	switch v := value.(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			t.Fatalf("numeric value %v is not a number: %v", value, err)
		}
		return f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			t.Fatalf("numeric value %q is not a number: %v", v, err)
		}
		return f
	default:
		t.Fatalf("unexpected numeric value %v (%T)", value, value)
		return 0
	}
}

func (h *diffHarness) godoConfirm(t *testing.T, id int64) {
	t.Helper()
	h.godoExecuteKWRequired(t, "sale.order", "action_confirm", id)
}

func (h *diffHarness) odooConfirm(t *testing.T, id int64) {
	t.Helper()
	h.odooExecuteKWRequired(t, "sale.order", "action_confirm", id)
}

func (h *diffHarness) godoUnlinkOrder(t *testing.T, id int64) {
	t.Helper()
	h.godoExecuteKWRequired(t, "sale.order", "unlink", id)
}

func (h *diffHarness) odooUnlinkOrder(t *testing.T, id int64) {
	t.Helper()
	h.odooExecuteKWRequired(t, "sale.order", "unlink", id)
}

func (h *diffHarness) godoExecuteKWRequired(t *testing.T, model, method string, id int64) {
	t.Helper()
	_, class, err := h.godoExecuteKW(t, model, method, []interface{}{[]interface{}{id}}, nil)
	if err != nil {
		t.Fatalf("godo %s.%s(%d) failed: %v", model, method, id, err)
	}
	if class != nil {
		t.Fatalf("godo %s.%s(%d) raised %s: %s", model, method, id, class.Name, class.Message)
	}
}

func (h *diffHarness) odooExecuteKWRequired(t *testing.T, model, method string, id int64) {
	t.Helper()
	_, class, err := h.odooExecuteKW(t, model, method, []interface{}{[]interface{}{id}}, nil)
	if err != nil {
		t.Fatalf("reference %s.%s(%d) failed: %v", model, method, id, err)
	}
	if class != nil {
		t.Fatalf("reference %s.%s(%d) raised %s: %s", model, method, id, class.Name, class.Message)
	}
}

func (h *diffHarness) godoRecordCount(t *testing.T, model string, id int64) int {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"id", "=", id}},
		"fields": []interface{}{"id"},
		"limit":  1,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read %s %d failed: %v", model, id, err)
	}
	return len(envelope.Records)
}

func (h *diffHarness) odooRecordCount(t *testing.T, model string, id int64) int {
	t.Helper()
	var records []map[string]interface{}
	domain := []interface{}{[]interface{}{"id", "=", id}}
	if err := h.odoo.ExecuteKW(h.ctx, model, "search_read", []interface{}{domain}, map[string]interface{}{
		"fields": []string{"id"}, "limit": 1,
	}, &records); err != nil {
		t.Fatalf("reference search_read %s %d failed: %v", model, id, err)
	}
	return len(records)
}
