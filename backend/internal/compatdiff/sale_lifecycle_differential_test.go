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
// The order name itself is not compared literally, because the two systems
// keep independent counters, but the form must match: the reference names new
// orders S<5 zero-padded digits> from a company-less ir.sequence (prefix "S",
// padding 5), and godo's sequence migration 000006 makes its trigger and
// ir.sequence row produce the same form. compareOrderNameForm therefore treats
// a prefix mismatch as a failure rather than a recorded divergence.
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
		gDirectOrder, oDirectOrder                 int64
		gDirectLine, oDirectLine                   int64
		gLockedOrder, oLockedOrder                 int64
		gLockedLine, oLockedLine                   int64
	)
	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one to actually remove the seeded records.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		// A confirmed order cannot be unlinked (on either side) until it is
		// cancelled, so cancel whatever is still open before deleting. A locked
		// order refuses cancellation, so unlock the lock-step order first.
		if gLockedOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_unlock",
				[]interface{}{[]interface{}{gLockedOrder}}, nil)
		}
		if oLockedOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_unlock",
				[]interface{}{[]interface{}{oLockedOrder}}, nil)
		}
		for _, id := range []int64{gOrder, gDraftOrder, gDirectOrder, gLockedOrder} {
			if id != 0 {
				h.godoExecuteKW(t, "sale.order", "action_cancel",
					[]interface{}{[]interface{}{id}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}
		for _, id := range []int64{oOrder, oDraftOrder, oDirectOrder, oLockedOrder} {
			if id != 0 {
				h.odooExecuteKW(t, "sale.order", "action_cancel",
					[]interface{}{[]interface{}{id}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}

		for _, record := range []struct {
			model string
			id    int64
		}{
			{"sale.order.line", gLineA}, {"sale.order.line", gLineB}, {"sale.order.line", gDraftLine},
			{"sale.order.line", gDirectLine}, {"sale.order.line", gLockedLine},
			{"sale.order", gOrder}, {"sale.order", gDraftOrder}, {"sale.order", gDirectOrder},
			{"sale.order", gLockedOrder},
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
			{"sale.order.line", oDirectLine}, {"sale.order.line", oLockedLine},
			{"sale.order", oOrder}, {"sale.order", oDraftOrder}, {"sale.order", oDirectOrder},
			{"sale.order", oLockedOrder},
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

	// --- Step 4: action_cancel on a confirmed order returns the cancel wizard
	// The reference's action_cancel does not write state for a non-draft order:
	// it returns the sale.order.cancel form act_window and leaves the state
	// alone. The state write happens only when that wizard's action_cancel is
	// confirmed. godo reproduces that, and keeps the direct write for callers
	// passing disable_cancel_warning (Step 4b).
	gCancelResult, gCancelClass, gCancelErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{gOrder}}, nil)
	if gCancelErr != nil {
		t.Fatalf("godo action_cancel failed at the transport level: %v", gCancelErr)
	}
	oCancelResult, oCancelClass, oCancelErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oOrder}}, nil)
	if oCancelErr != nil {
		t.Fatalf("reference action_cancel failed at the transport level: %v", oCancelErr)
	}
	if gCancelClass != nil || oCancelClass != nil {
		t.Fatalf("action_cancel raised an error: godo=%+v reference=%+v", gCancelClass, oCancelClass)
	}
	gWizardAction, gIsAction := gCancelResult.(map[string]interface{})
	oWizardAction, oIsAction := oCancelResult.(map[string]interface{})
	if !gIsAction || !oIsAction {
		t.Fatalf("action_cancel did not return an action: godo=%#v reference=%#v", gCancelResult, oCancelResult)
	}
	h.compareStringField(t, "cancel wizard action type", gWizardAction["type"], oWizardAction["type"])
	h.compareStringField(t, "cancel wizard action res_model", gWizardAction["res_model"], oWizardAction["res_model"])
	h.compareStringField(t, "cancel wizard action view_mode", gWizardAction["view_mode"], oWizardAction["view_mode"])
	h.compareStringField(t, "cancel wizard action target", gWizardAction["target"], oWizardAction["target"])
	h.compareStringField(t, "cancel wizard action name", gWizardAction["name"], oWizardAction["name"])
	if got, _ := gWizardAction["res_model"].(string); got != "sale.order.cancel" {
		t.Errorf("godo action_cancel res_model = %q, want %q", got, "sale.order.cancel")
	}
	gWizardCtx, _ := gWizardAction["context"].(map[string]interface{})
	oWizardCtx, _ := oWizardAction["context"].(map[string]interface{})
	if gWizardCtx == nil || oWizardCtx == nil {
		t.Fatalf("cancel wizard action context missing: godo=%#v reference=%#v", gWizardAction["context"], oWizardAction["context"])
	}
	if got, _ := gWizardCtx["default_order_id"].(float64); int64(got) != gOrder {
		t.Errorf("godo cancel wizard context default_order_id = %v, want the order %d", gWizardCtx["default_order_id"], gOrder)
	}
	if got, _ := oWizardCtx["default_order_id"].(float64); int64(got) != oOrder {
		t.Errorf("reference cancel wizard context default_order_id = %v, want the order %d", oWizardCtx["default_order_id"], oOrder)
	}
	if gWizardCtx["mark_so_as_canceled"] != true || oWizardCtx["mark_so_as_canceled"] != true {
		t.Errorf("cancel wizard context mark_so_as_canceled diverges: godo %v, reference %v",
			gWizardCtx["mark_so_as_canceled"], oWizardCtx["mark_so_as_canceled"])
	}
	h.compareStringField(t, "cancel wizard context model_description", gWizardCtx["model_description"], oWizardCtx["model_description"])
	// Recorded divergences: the reference action also carries view_id and, from
	// its mail subsystem, default_template_id/default_email_layout_xmlid. godo
	// has no mail module, so it returns neither; the keys are absent rather
	// than invented empty.
	if _, ok := gWizardAction["view_id"]; !ok {
		t.Logf("recorded divergence: godo's cancel wizard action has no view_id (reference %v)", oWizardAction["view_id"])
	}
	if _, ok := gWizardCtx["default_template_id"]; !ok {
		t.Logf("recorded divergence: godo has no mail subsystem, so the cancel wizard action carries no "+
			"default_template_id (reference %v) or default_email_layout_xmlid (reference %v)",
			oWizardCtx["default_template_id"], oWizardCtx["default_email_layout_xmlid"])
	}

	// The action itself must not cancel: the state is still confirmed on both.
	gPending := h.rpcReadFields(t, true, "sale.order", gOrder, "state")
	oPending := h.rpcReadFields(t, false, "sale.order", oOrder, "state")
	h.compareStringField(t, "state after cancel wizard action", gPending["state"], oPending["state"])
	if got, _ := gPending["state"].(string); got != "sale" {
		t.Errorf("godo state = %q after the wizard action, want %q (only the wizard's confirm cancels)", got, "sale")
	}

	// Only the wizard's action_cancel writes state=cancel. Its order_id is the
	// default the action carried.
	gWizard := h.godoCreateModel(t, "sale.order.cancel", map[string]interface{}{"order_id": gOrder})
	oWizard := h.odooCreateModel(t, "sale.order.cancel", map[string]interface{}{"order_id": oOrder})
	gConfirmResult, gConfirmClass, gConfirmErr := h.godoExecuteKW(t, "sale.order.cancel", "action_cancel",
		[]interface{}{[]interface{}{gWizard}}, nil)
	if gConfirmErr != nil {
		t.Fatalf("godo sale.order.cancel action_cancel failed at the transport level: %v", gConfirmErr)
	}
	oConfirmResult, oConfirmClass, oConfirmErr := h.odooExecuteKW(t, "sale.order.cancel", "action_cancel",
		[]interface{}{[]interface{}{oWizard}}, nil)
	if oConfirmErr != nil {
		t.Fatalf("reference sale.order.cancel action_cancel failed at the transport level: %v", oConfirmErr)
	}
	if gConfirmClass != nil || oConfirmClass != nil {
		t.Fatalf("sale.order.cancel action_cancel raised an error: godo=%+v reference=%+v", gConfirmClass, oConfirmClass)
	}
	if gConfirmResult != true || oConfirmResult != true {
		t.Errorf("cancel wizard confirm result diverges: godo %v, reference %v", gConfirmResult, oConfirmResult)
	} else {
		h.logf("equivalent: the cancel wizard's action_cancel returns true on both systems")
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

	// --- Step 4b: disable_cancel_warning cancels directly, no wizard --------
	// This is the flag the reference's own cancel wizard sends, and the path a
	// caller that does not want a prompt uses; it must write state=cancel and
	// return true rather than an action.
	gDirectOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oDirectOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gDirectLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gDirectOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})
	oDirectLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oDirectOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
		"tax_id": noReferenceTax,
	})
	h.godoConfirm(t, gDirectOrder)
	h.odooConfirm(t, oDirectOrder)

	directCtx := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
	gDirectResult, gDirectClass, gDirectErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{gDirectOrder}}, directCtx)
	if gDirectErr != nil {
		t.Fatalf("godo action_cancel(disable_cancel_warning) failed at the transport level: %v", gDirectErr)
	}
	oDirectResult, oDirectClass, oDirectErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oDirectOrder}}, directCtx)
	if oDirectErr != nil {
		t.Fatalf("reference action_cancel(disable_cancel_warning) failed at the transport level: %v", oDirectErr)
	}
	if gDirectClass != nil || oDirectClass != nil {
		t.Fatalf("action_cancel(disable_cancel_warning) raised an error: godo=%+v reference=%+v", gDirectClass, oDirectClass)
	}
	if gDirectResult != true || oDirectResult != true {
		t.Errorf("action_cancel(disable_cancel_warning) result diverges: godo %v, reference %v", gDirectResult, oDirectResult)
	} else {
		h.logf("equivalent: action_cancel(disable_cancel_warning) returns true and skips the wizard on both systems")
	}
	gDirectState := h.rpcReadFields(t, true, "sale.order", gDirectOrder, "state")
	oDirectState := h.rpcReadFields(t, false, "sale.order", oDirectOrder, "state")
	h.compareStringField(t, "disable_cancel_warning cancelled state", gDirectState["state"], oDirectState["state"])
	if got, _ := gDirectState["state"].(string); got != "cancel" {
		t.Errorf("godo state = %q after action_cancel(disable_cancel_warning), want %q", got, "cancel")
	}
	h.godoUnlinkOrder(t, gDirectOrder)
	h.odooUnlinkOrder(t, oDirectOrder)
	if h.godoRecordCount(t, "sale.order", gDirectOrder) != 0 {
		t.Errorf("godo order %d still exists after the direct cancel + unlink", gDirectOrder)
	}
	if h.odooRecordCount(t, "sale.order", oDirectOrder) != 0 {
		t.Errorf("reference order %d still exists after the direct cancel + unlink", oDirectOrder)
	}
	gDirectLine, oDirectLine, gDirectOrder, oDirectOrder = 0, 0, 0, 0

	// --- Step 4c: a locked order refuses cancellation ----------------------
	// action_lock/action_unlock flip sale.order.locked, and action_cancel raises
	// UserError before it decides whether to show the cancel wizard, so the guard
	// fires with and without disable_cancel_warning. sale.group_auto_done_setting
	// exists on the pinned reference (id 54, "Lock Confirmed Sales") but has zero
	// members there, so the admin-created order below is NOT auto-locked by
	// action_confirm on either system; godo does not model that group or its
	// conditional auto-lock.
	gLockedOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oLockedOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLockedLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gLockedOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})
	oLockedLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oLockedOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
		"tax_id": noReferenceTax,
	})
	h.godoConfirm(t, gLockedOrder)
	h.odooConfirm(t, oLockedOrder)

	gAfterConfirmLock := h.rpcReadFields(t, true, "sale.order", gLockedOrder, "locked")
	oAfterConfirmLock := h.rpcReadFields(t, false, "sale.order", oLockedOrder, "locked")
	if gAfterConfirmLock["locked"] != false || oAfterConfirmLock["locked"] != false {
		t.Errorf("confirmed order locked flag diverges: godo %v, reference %v "+
			"(admin has no sale.group_auto_done_setting membership on the pinned reference, so neither auto-locks)",
			gAfterConfirmLock["locked"], oAfterConfirmLock["locked"])
	}

	const lockedCancelMessage = "You cannot cancel a locked order. Please unlock it first."

	if _, gLockClass, gLockErr := h.godoExecuteKW(t, "sale.order", "action_lock",
		[]interface{}{[]interface{}{gLockedOrder}}, nil); gLockErr != nil {
		t.Fatalf("godo action_lock failed at the transport level: %v", gLockErr)
	} else if gLockClass != nil {
		t.Fatalf("godo action_lock raised %s: %s", gLockClass.Name, gLockClass.Message)
	}
	if _, oLockClass, oLockErr := h.odooExecuteKW(t, "sale.order", "action_lock",
		[]interface{}{[]interface{}{oLockedOrder}}, nil); oLockErr != nil {
		t.Fatalf("reference action_lock failed at the transport level: %v", oLockErr)
	} else if oLockClass != nil {
		t.Fatalf("reference action_lock raised %s: %s", oLockClass.Name, oLockClass.Message)
	}

	gLockedFlag := h.rpcReadFields(t, true, "sale.order", gLockedOrder, "locked")
	oLockedFlag := h.rpcReadFields(t, false, "sale.order", oLockedOrder, "locked")
	if gLockedFlag["locked"] != true || oLockedFlag["locked"] != true {
		t.Errorf("action_lock result diverges: godo locked=%v, reference locked=%v",
			gLockedFlag["locked"], oLockedFlag["locked"])
	} else {
		h.logf("equivalent: action_lock sets sale.order.locked=true on both systems")
	}

	for _, tc := range []struct {
		label  string
		kwargs map[string]interface{}
	}{
		{"action_cancel on a locked order", nil},
		{"action_cancel(disable_cancel_warning) on a locked order",
			map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}},
	} {
		_, gClass, gErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
			[]interface{}{[]interface{}{gLockedOrder}}, tc.kwargs)
		if gErr != nil {
			t.Fatalf("godo %s failed at the transport level: %v", tc.label, gErr)
		}
		_, oClass, oErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
			[]interface{}{[]interface{}{oLockedOrder}}, tc.kwargs)
		if oErr != nil {
			t.Fatalf("reference %s failed at the transport level: %v", tc.label, oErr)
		}
		if oClass == nil {
			t.Fatalf("reference %s did not raise; the locked guard must run before the wizard", tc.label)
		}
		if gClass == nil {
			t.Errorf("godo %s did not raise; the reference raises %s: %s", tc.label, oClass.Name, oClass.Message)
			continue
		}
		if gClass.Name != oClass.Name {
			t.Errorf("%s error class diverges: godo %q != reference %q", tc.label, gClass.Name, oClass.Name)
		}
		if gClass.Message != oClass.Message {
			t.Errorf("%s message diverges: godo %q != reference %q", tc.label, gClass.Message, oClass.Message)
		}
		if gClass.Message != lockedCancelMessage {
			t.Errorf("%s message = %q, want the reference text %q", tc.label, gClass.Message, lockedCancelMessage)
		}
	}

	gRefusedState := h.rpcReadFields(t, true, "sale.order", gLockedOrder, "state")
	oRefusedState := h.rpcReadFields(t, false, "sale.order", oLockedOrder, "state")
	h.compareStringField(t, "state after locked cancellation refusals", gRefusedState["state"], oRefusedState["state"])
	if gRefusedState["state"] != "sale" {
		t.Errorf("godo state = %v after the refused cancels, want sale", gRefusedState["state"])
	}

	if _, gUnlockClass, gUnlockErr := h.godoExecuteKW(t, "sale.order", "action_unlock",
		[]interface{}{[]interface{}{gLockedOrder}}, nil); gUnlockErr != nil {
		t.Fatalf("godo action_unlock failed at the transport level: %v", gUnlockErr)
	} else if gUnlockClass != nil {
		t.Fatalf("godo action_unlock raised %s: %s", gUnlockClass.Name, gUnlockClass.Message)
	}
	if _, oUnlockClass, oUnlockErr := h.odooExecuteKW(t, "sale.order", "action_unlock",
		[]interface{}{[]interface{}{oLockedOrder}}, nil); oUnlockErr != nil {
		t.Fatalf("reference action_unlock failed at the transport level: %v", oUnlockErr)
	} else if oUnlockClass != nil {
		t.Fatalf("reference action_unlock raised %s: %s", oUnlockClass.Name, oUnlockClass.Message)
	}

	gUnlockedFlag := h.rpcReadFields(t, true, "sale.order", gLockedOrder, "locked")
	oUnlockedFlag := h.rpcReadFields(t, false, "sale.order", oLockedOrder, "locked")
	if gUnlockedFlag["locked"] != false || oUnlockedFlag["locked"] != false {
		t.Errorf("action_unlock result diverges: godo locked=%v, reference locked=%v",
			gUnlockedFlag["locked"], oUnlockedFlag["locked"])
	} else {
		h.logf("equivalent: action_unlock sets sale.order.locked=false on both systems")
	}

	// Unlocking restores the direct cancel path.
	gLockedFinal, gLockedFinalClass, gLockedFinalErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{gLockedOrder}}, directCtx)
	if gLockedFinalErr != nil {
		t.Fatalf("godo action_cancel after unlock failed at the transport level: %v", gLockedFinalErr)
	}
	oLockedFinal, oLockedFinalClass, oLockedFinalErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oLockedOrder}}, directCtx)
	if oLockedFinalErr != nil {
		t.Fatalf("reference action_cancel after unlock failed at the transport level: %v", oLockedFinalErr)
	}
	if gLockedFinalClass != nil || oLockedFinalClass != nil {
		t.Fatalf("action_cancel after unlock raised an error: godo=%+v reference=%+v", gLockedFinalClass, oLockedFinalClass)
	}
	if gLockedFinal != true || oLockedFinal != true {
		t.Errorf("action_cancel after unlock result diverges: godo %v, reference %v", gLockedFinal, oLockedFinal)
	} else {
		h.logf("equivalent: cancelling succeeds again after action_unlock on both systems")
	}
	gLockedFinalState := h.rpcReadFields(t, true, "sale.order", gLockedOrder, "state")
	oLockedFinalState := h.rpcReadFields(t, false, "sale.order", oLockedOrder, "state")
	h.compareStringField(t, "state after unlock + cancel", gLockedFinalState["state"], oLockedFinalState["state"])
	if gLockedFinalState["state"] != "cancel" {
		t.Errorf("godo state = %v after unlock + cancel, want cancel", gLockedFinalState["state"])
	}

	h.godoUnlinkOrder(t, gLockedOrder)
	h.odooUnlinkOrder(t, oLockedOrder)
	if h.godoRecordCount(t, "sale.order", gLockedOrder) != 0 {
		t.Errorf("godo locked order %d still exists after unlock + cancel + unlink", gLockedOrder)
	}
	if h.odooRecordCount(t, "sale.order", oLockedOrder) != 0 {
		t.Errorf("reference locked order %d still exists after unlock + cancel + unlink", oLockedOrder)
	}
	gLockedLine, oLockedLine, gLockedOrder, oLockedOrder = 0, 0, 0, 0

	// --- Step 5: a draft order cancels directly (no wizard) then unlinks ----
	// _show_cancel_wizard is False for a draft, so action_cancel writes cancel
	// immediately even without disable_cancel_warning and returns true.
	gDraftOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oDraftOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gDraftLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gDraftOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})
	oDraftLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oDraftOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 1.0,
	})

	gDraftResult, gDraftClass, gDraftErr := h.godoExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{gDraftOrder}}, nil)
	if gDraftErr != nil {
		t.Fatalf("godo action_cancel of a draft failed at the transport level: %v", gDraftErr)
	}
	oDraftResult, oDraftClass, oDraftErr := h.odooExecuteKW(t, "sale.order", "action_cancel",
		[]interface{}{[]interface{}{oDraftOrder}}, nil)
	if oDraftErr != nil {
		t.Fatalf("reference action_cancel of a draft failed at the transport level: %v", oDraftErr)
	}
	if gDraftClass != nil || oDraftClass != nil {
		t.Fatalf("draft action_cancel raised an error: godo=%+v reference=%+v", gDraftClass, oDraftClass)
	}
	if gDraftResult != true || oDraftResult != true {
		t.Errorf("draft action_cancel result diverges: godo %v, reference %v", gDraftResult, oDraftResult)
	}
	gDraftState := h.rpcReadFields(t, true, "sale.order", gDraftOrder, "state")
	oDraftState := h.rpcReadFields(t, false, "sale.order", oDraftOrder, "state")
	h.compareStringField(t, "draft direct cancel state", gDraftState["state"], oDraftState["state"])
	if got, _ := gDraftState["state"].(string); got != "cancel" {
		t.Errorf("godo draft state = %q after action_cancel, want %q", got, "cancel")
	}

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

// compareOrderNameForm requires the two order names to have the same form:
// the same letter prefix followed by the same number of zero-padded digits.
// The counters differ between systems, so the digits themselves are not
// compared; a different prefix or padding is a failure. The reference's form is
// S + five digits and godo's sequence migration 000006 produces the same, so a
// mismatch such as the old SO prefix is a regression rather than a recorded
// divergence.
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
	if gm == nil || om == nil {
		return
	}
	if gm[1] != om[1] {
		t.Errorf("order name prefix diverges: godo %q vs reference %q (godo %q, reference %q)",
			gm[1], om[1], g, o)
		return
	}
	if len(gm[2]) != len(om[2]) {
		t.Errorf("order name padding diverges: godo %q vs reference %q", g, o)
		return
	}
	h.logf("equivalent: order name form %q matches the reference form", g)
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
