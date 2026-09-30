package compatdiff

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestAccountAccountTypeSurfaceDifferential covers APP-ACC-001q and
// APP-ACC-001t. The reference declares account.account.account_type as a stored
// selection of eighteen values and types all of its seeded accounts; godo
// originally declared internal_type as a selection with an empty value list and
// stored four invented spellings (current_assets, receivable, payable,
// liquidity) on only five of its accounts. APP-ACC-001q moved godo onto the
// reference vocabulary and APP-ACC-001t removed the dead Odoo 15/16 surface
// entirely: account.account no longer offers user_type_id or internal_type, and
// the account.account.type model is gone. This test does two things: it pins
// the reference's selection list and requires godo's served field set to match
// it, and it drives one sale invoice and one registered payment on each system
// and compares the account type each side assigns to the lines those flows
// produce.
//
// It does NOT compare account codes or names: godo's dev chart is not the
// reference's and Odoo 18 computes account.code from code_store. Only the
// account ROLE (godo account_type vs reference account_type) is compared.
func TestAccountAccountTypeSurfaceDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	for _, model := range []string{
		"account.payment.register", "sale.advance.payment.inv", "account.move",
	} {
		if !h.godoHasModel(t, model) {
			t.Skipf("godo does not expose %s; skipping account.account type surface differential", model)
		}
	}

	// --- Surface: the selection both sides declare -------------------------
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
	accountDef := func(side, field string) map[string]interface{} {
		t.Helper()
		result := h.callModelRPC(t, side, "account.account", "fields_get", []interface{}{
			[]interface{}{field},
			[]interface{}{"type", "string", "store", "selection"},
		})
		all, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s account.account.fields_get returned %T, want an object keyed by field name", side, result)
		}
		def, ok := all[field].(map[string]interface{})
		if !ok {
			t.Fatalf("%s account.account has no %s field: %v", side, field, all)
		}
		return def
	}

	refDef := accountDef("reference", "account_type")
	godoDef := accountDef("godo", "account_type")

	// APP-ACC-001t: the Odoo 15/16 surface is dead on godo. fields_get must not
	// offer user_type_id or internal_type any more, and the account.account.type
	// model must not exist at all.
	deadRaw, deadClass, deadErr := h.godoExecuteKW(t, "account.account", "fields_get",
		[]interface{}{
			[]interface{}{"user_type_id", "internal_type", "account_type"},
			[]interface{}{"type"},
		}, nil)
	if deadErr != nil || deadClass != nil {
		t.Fatalf("godo account.account.fields_get: %v %+v", deadErr, deadClass)
	}
	deadDefs, ok := deadRaw.(map[string]interface{})
	if !ok {
		t.Fatalf("godo account.account.fields_get returned %T, want an object keyed by field name", deadRaw)
	}
	for _, dead := range []string{"user_type_id", "internal_type"} {
		if _, ok := deadDefs[dead]; ok {
			t.Errorf("godo account.account still serves removed Odoo 15/16 field %q", dead)
		}
	}
	if _, ok := deadDefs["account_type"]; !ok {
		t.Error("godo account.account no longer serves account_type")
	}
	if h.godoHasModel(t, "account.account.type") {
		t.Error("godo still exposes the removed account.account.type model")
	}

	// Pin the reference definition this test was written against so a change
	// in the shared pinned database is reported as drift rather than absorbed.
	if refDef["type"] != "selection" || refDef["store"] != true {
		t.Errorf("pinned reference account.account.account_type changed: type=%v store=%v, want selection/true",
			refDef["type"], refDef["store"])
	}
	wantSelection := [][2]string{
		{"asset_receivable", "Receivable"},
		{"asset_cash", "Bank and Cash"},
		{"asset_current", "Current Assets"},
		{"asset_non_current", "Non-current Assets"},
		{"asset_prepayments", "Prepayments"},
		{"asset_fixed", "Fixed Assets"},
		{"liability_payable", "Payable"},
		{"liability_credit_card", "Credit Card"},
		{"liability_current", "Current Liabilities"},
		{"liability_non_current", "Non-current Liabilities"},
		{"equity", "Equity"},
		{"equity_unaffected", "Current Year Earnings"},
		{"income", "Income"},
		{"income_other", "Other Income"},
		{"expense", "Expenses"},
		{"expense_depreciation", "Depreciation"},
		{"expense_direct_cost", "Cost of Revenue"},
		{"off_balance", "Off-Balance Sheet"},
	}
	refSelection := selectionPairs(refDef)
	if !reflect.DeepEqual(refSelection, wantSelection) {
		t.Errorf("pinned reference account.account.account_type selection changed:\n got %v\n want %v", refSelection, wantSelection)
	}
	godoSelection := selectionPairs(godoDef)
	if !reflect.DeepEqual(godoSelection, refSelection) {
		t.Errorf("account.account type selection diverges:\n godo account_type      = %v\n reference account_type = %v",
			godoSelection, refSelection)
	}
	if godoDef["type"] != refDef["type"] || godoDef["store"] != refDef["store"] {
		t.Errorf("account.account type surface diverges: godo type=%v store=%v, reference type=%v store=%v",
			godoDef["type"], godoDef["store"], refDef["type"], refDef["store"])
	}
	declared := make(map[string]bool, len(refSelection))
	for _, pair := range refSelection {
		declared[pair[0]] = true
	}
	h.logf("equivalent: account.account type surface -> %d selection values, type %v, store %v on both",
		len(refSelection), refDef["type"], refDef["store"])

	// --- Drive a sale invoice and a registered payment ---------------------
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-AccountType-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-AccountType-Service-%s", seedPrefix, suffix)

	var (
		gPartner, oPartner                      int64
		gProduct, oProduct                      int64
		gOrder, oOrder                          int64
		gLine, oLine                            int64
		gInvoice, oInvoice                      int64
		gSeedAccount, gSeedJournal, gReceivable int64
		gWizards, oWizards                      []int64
		gPayment, oPayment                      int64
	)

	t.Cleanup(func() {
		for _, id := range gWizards {
			h.deleteModelRPC(t, "godo", "account.payment.register", id)
		}
		for _, id := range oWizards {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment.register", "unlink", id)
		}
		if gPayment != 0 {
			h.accountPaymentCallBestEffort(t, "godo", "account.payment", "action_cancel", gPayment)
			h.deleteModelRPC(t, "godo", "account.payment", gPayment)
		}
		if oPayment != 0 {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment", "action_cancel", oPayment)
			h.deleteModelRPC(t, "reference", "account.payment", oPayment)
		}
		if gInvoice != 0 {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, gInvoice, false)}, nil)
			h.deleteModelRPC(t, "godo", "account.move", gInvoice)
		}
		if oInvoice != 0 {
			h.accountPaymentCallBestEffort(t, "reference", "account.move", "button_draft", oInvoice)
			h.odooUnlinkModel(t, "account.move", oInvoice)
		}
		directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
		if gOrder != 0 {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, directCancel)
		}
		if oOrder != 0 {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}}, directCancel)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "reference", record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"account.journal", gSeedJournal}, {"account.account", gSeedAccount}, {"account.account", gReceivable}} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
		if gProduct != 0 {
			h.deleteModelRPC(t, "godo", "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooUnlinkModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal for the product line and a receivable account for the invoice's
	// balancing payment_term line.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gSeedAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7T" + suffix[len(suffix)-6:], "name": seedPrefix + " AccountType Product Sales " + suffix,
			"account_type": "income",
		})
		gSeedJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " AccountType Invoices " + suffix, "code": "ZT" + suffix[len(suffix)-5:],
			"type": "sale", "default_account_id": gSeedAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7U" + suffix[len(suffix)-5:], "name": seedPrefix + " AccountType Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})

	moveLineRows := func(side string, move int64) []map[string]interface{} {
		t.Helper()
		return h.accountPaymentSearchRead(t, side, "account.move.line",
			[]interface{}{[]interface{}{"move_id", "=", move}},
			[]interface{}{"account_id", "display_type", "debit", "credit"})
	}
	lineRole := func(side string, row map[string]interface{}) string {
		t.Helper()
		if side == "godo" {
			return h.godoAccountRole(t, row["account_id"])
		}
		return h.odooAccountRole(t, row["account_id"])
	}
	roleByDisplayType := func(side string, rows []map[string]interface{}, displayType string) string {
		t.Helper()
		for _, row := range rows {
			if cfString(row["display_type"]) == displayType {
				return lineRole(side, row)
			}
		}
		t.Fatalf("%s move has no %s line among %d line(s)", side, displayType, len(rows))
		return ""
	}
	assertRole := func(label, got, want string, rows int) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
		if !declared[got] {
			t.Errorf("%s = %q, which is not one of the reference's declared account_type values", label, got)
		}
	}

	// Step 1: one confirmed order for a service product.
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderName, oOrderName := h.godoOrderName(t, gOrder), h.odooOrderName(t, oOrder)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)

	// Step 2: invoice it, on both sides, and post the invoice.
	gWizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
		[]interface{}{[]interface{}{gWizard}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices: %v %+v", err, class)
	}
	odooContext := map[string]interface{}{"context": map[string]interface{}{
		"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext)
	if err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
	}
	oWizard := firstID(raw)
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
		[]interface{}{[]interface{}{oWizard}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices: %v %+v", err, class)
	}

	headerFields := []interface{}{"id"}
	gMoves := h.godoSearchRecords(t, "account.move",
		[]interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, headerFields, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": headerFields}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move: %v", err)
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("invoices for the order: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	gInvoice, oInvoice = asInt64(gMoves[0]["id"]), asInt64(oMoves[0]["id"])
	h.godoExecuteKWRequired(t, "account.move", "action_post", gInvoice)
	h.odooExecuteKWRequired(t, "account.move", "action_post", oInvoice)

	// The sale invoice's product line credits the income account and its
	// payment-term line debits the receivable account on BOTH systems.
	gInvRows, oInvRows := moveLineRows("godo", gInvoice), moveLineRows("reference", oInvoice)
	gProductRole := roleByDisplayType("godo", gInvRows, "product")
	oProductRole := roleByDisplayType("reference", oInvRows, "product")
	gTermRole := roleByDisplayType("godo", gInvRows, "payment_term")
	oTermRole := roleByDisplayType("reference", oInvRows, "payment_term")
	assertRole("godo sale invoice product line account type", gProductRole, "income", len(gInvRows))
	assertRole("reference sale invoice product line account_type", oProductRole, "income", len(oInvRows))
	assertRole("godo sale invoice payment-term line account type", gTermRole, "asset_receivable", len(gInvRows))
	assertRole("reference sale invoice payment-term line account_type", oTermRole, "asset_receivable", len(oInvRows))
	if gProductRole != oProductRole || gTermRole != oTermRole {
		t.Errorf("sale invoice account roles diverge: godo %q/%q, reference %q/%q", gProductRole, gTermRole, oProductRole, oTermRole)
	}
	h.logf("equivalent: sale invoice account roles -> product line %q, payment-term line %q on both", gProductRole, gTermRole)

	// Step 3: register a partial payment through account.payment.register and
	// compare the type of the two accounts its journal entry uses.
	gJournal := h.accountPaymentJournalID(t, "godo", "BNK1")
	oJournal := h.accountPaymentJournalID(t, "reference", "BNK1")
	register := func(side string, invoice, journal int64, amount float64) int64 {
		t.Helper()
		ctx := map[string]interface{}{
			"active_model": "account.move", "active_ids": []interface{}{invoice}, "active_id": invoice,
		}
		values := map[string]interface{}{
			"payment_date": "2026-09-14", "journal_id": journal, "amount": amount,
		}
		wizardID := firstID(h.callModelRPCContext(t, side, "account.payment.register", "create", []interface{}{values}, ctx))
		if side == "godo" {
			gWizards = append(gWizards, wizardID)
		} else {
			oWizards = append(oWizards, wizardID)
		}
		action := h.callModelRPCContext(t, side, "account.payment.register", "action_create_payments",
			[]interface{}{[]interface{}{wizardID}}, ctx)
		fields, ok := action.(map[string]interface{})
		if !ok {
			t.Fatalf("%s action_create_payments returned %#v, want an action object", side, action)
		}
		paymentID := asInt64(fields["res_id"])
		if paymentID == 0 {
			t.Fatalf("%s register action returned no res_id: %#v", side, fields)
		}
		return paymentID
	}
	gPayment = register("godo", gInvoice, gJournal, 40.0)
	oPayment = register("reference", oInvoice, oJournal, 40.0)

	paymentRoles := func(side string, payment int64) (liquidity, receivable string) {
		t.Helper()
		rows := moveLineRows(side, h.accountPaymentMoveID(t, side, payment))
		if len(rows) != 2 {
			t.Fatalf("%s payment %d move line rows = %d, want 2", side, payment, len(rows))
		}
		for _, row := range rows {
			debit, ok := numericFrom(row["debit"])
			if !ok {
				t.Fatalf("%s payment %d line debit not numeric: %#v", side, payment, row)
			}
			if debit > 0 {
				liquidity = lineRole(side, row)
			} else {
				receivable = lineRole(side, row)
			}
		}
		return liquidity, receivable
	}
	gLiqRole, gRecvRole := paymentRoles("godo", gPayment)
	oLiqRole, oRecvRole := paymentRoles("reference", oPayment)
	assertRole("godo registered payment outstanding-receipts line account type", gLiqRole, "asset_current", 2)
	assertRole("reference registered payment outstanding-receipts line account_type", oLiqRole, "asset_current", 2)
	assertRole("godo registered payment receivable line account type", gRecvRole, "asset_receivable", 2)
	assertRole("reference registered payment receivable line account_type", oRecvRole, "asset_receivable", 2)
	if gLiqRole != oLiqRole || gRecvRole != oRecvRole {
		t.Errorf("registered payment account roles diverge: godo %q/%q, reference %q/%q", gLiqRole, gRecvRole, oLiqRole, oRecvRole)
	}
	h.logf("equivalent: registered payment account roles -> outstanding-receipts line %q, receivable line %q on both", gLiqRole, gRecvRole)
}

// TestAccountAccountCompanyIdsDifferential covers APP-ACC-001u. The pinned
// reference dropped account.account.company_id -- a scalar many2one -- in favour
// of company_ids, a many2many to res.company through
// account_account_res_company_rel, because Odoo 17 made accounts shareable
// across companies. godo still declared the scalar. This test pins both sides'
// served field definitions on account.account, and drives one ZQ7 account on
// each side, requiring company_ids to round-trip through the junction rather
// than a column.
//
// Scope note: it only inspects account.account. The reference (and godo) still
// declare a scalar company_id on account.journal and the other accounting
// models, so those are deliberately not touched or compared here.
func TestAccountAccountCompanyIdsDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	fieldDefs := func(side string) map[string]interface{} {
		t.Helper()
		result := h.callModelRPC(t, side, "account.account", "fields_get", []interface{}{
			[]interface{}{"company_id", "company_ids"},
			[]interface{}{"type", "relation", "string", "store", "required"},
		})
		defs, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s account.account.fields_get returned %T, want an object keyed by field name", side, result)
		}
		return defs
	}

	refFields := fieldDefs("reference")
	godoFields := fieldDefs("godo")

	refCompanyIDs, ok := refFields["company_ids"].(map[string]interface{})
	if !ok {
		t.Fatalf("pinned reference account.account no longer declares company_ids: %#v", refFields)
	}
	if _, present := refFields["company_id"]; present {
		t.Errorf("pinned reference account.account.company_id reappeared: %#v", refFields["company_id"])
	}
	if refCompanyIDs["type"] != "many2many" || refCompanyIDs["relation"] != "res.company" ||
		refCompanyIDs["string"] != "Companies" || refCompanyIDs["store"] != true || refCompanyIDs["required"] != true {
		t.Fatalf("pinned reference account.account.company_ids changed: %#v", refCompanyIDs)
	}
	if _, present := godoFields["company_id"]; present {
		t.Errorf("godo account.account still serves the scalar company_id: %#v", godoFields["company_id"])
	}
	godoCompanyIDs, ok := godoFields["company_ids"].(map[string]interface{})
	if !ok {
		t.Fatalf("godo account.account does not serve company_ids: %#v", godoFields)
	}
	// The label leg is an intentionally recorded pair, not an equality leg:
	// the owner-approved ORM-001e rename makes godo's display term
	// "Organisations" where the reference keeps Odoo's "Companies" (the
	// reference side is pinned to "Companies" above). Both values stay
	// asserted, so a silent move on either side still fails.
	if godoCompanyIDs["type"] != "many2many" || godoCompanyIDs["relation"] != "res.company" ||
		godoCompanyIDs["string"] != "Organisations" {
		t.Errorf("account.account.company_ids surface diverges from the recorded pair: godo %#v, want type=many2many relation=res.company string=Organisations", godoCompanyIDs)
	}
	// Recorded, not hidden: godo declares the junction-backed many2many stored
	// (store=true, matching the reference's stored relation table) but does not
	// require the set on create, where the reference requires company_ids. The
	// pair is pinned so a change on either side is reported rather than absorbed.
	// The required divergence cannot be closed today: godo's account_account
	// holds rows with no company at all, so a required set would invalidate them.
	if godoCompanyIDs["store"] != true || godoCompanyIDs["required"] != false {
		t.Errorf("recorded account.account.company_ids divergence changed: godo store=%v required=%v, want true/false",
			godoCompanyIDs["store"], godoCompanyIDs["required"])
	}
	h.logf("recorded divergence: account.account.company_ids godo store=%v required=%v, reference store=%v required=%v (godo declares the junction many2many stored but does not require the set)",
		godoCompanyIDs["store"], godoCompanyIDs["required"], refCompanyIDs["store"], refCompanyIDs["required"])

	// --- Behaviour: the set round-trips through the junction on both sides ---
	companyIDsOf := func(side string) []int64 {
		t.Helper()
		ids := h.searchIDsModel(t, side, "res.company", []interface{}{[]interface{}{"id", "!=", 0}})
		if len(ids) == 0 {
			t.Fatalf("%s has no res.company to scope the account with", side)
		}
		return ids
	}
	refCompanies := companyIDsOf("reference")
	if len(refCompanies) != 1 {
		t.Fatalf("pinned reference holds %d res.company rows, want 1; the account is scoped with one company", len(refCompanies))
	}
	godoCompanies := companyIDsOf("godo")

	m2m := func(value interface{}) []int64 {
		raw, ok := value.([]interface{})
		if !ok {
			return nil
		}
		ids := make([]int64, 0, len(raw))
		for _, item := range raw {
			ids = append(ids, asInt64(item))
		}
		return ids
	}

	suffix := fmt.Sprint(time.Now().UnixNano())
	var gAccount, oAccount int64
	t.Cleanup(func() {
		if gAccount != 0 {
			h.deleteModelRPC(t, "godo", "account.account", gAccount)
		}
		if oAccount != 0 {
			h.deleteModelRPC(t, "reference", "account.account", oAccount)
		}
	})

	gAccount = h.createModelRPC(t, "godo", "account.account", map[string]interface{}{
		"name":         seedPrefix + "-company-ids-account-" + suffix,
		"code":         "ZQ7G" + suffix,
		"account_type": "income",
		"company_ids":  []interface{}{[]interface{}{6, 0, []interface{}{godoCompanies[0]}}},
	})
	oAccount = h.createModelRPC(t, "reference", "account.account", map[string]interface{}{
		"name":         seedPrefix + "-company-ids-account-" + suffix,
		"code":         "ZQ7R" + suffix,
		"account_type": "income",
		"company_ids":  []interface{}{[]interface{}{6, 0, []interface{}{refCompanies[0]}}},
	})

	gSet := m2m(h.readModelRPC(t, "godo", "account.account", gAccount, []interface{}{"company_ids"})["company_ids"])
	oSet := m2m(h.readModelRPC(t, "reference", "account.account", oAccount, []interface{}{"company_ids"})["company_ids"])
	if len(gSet) != 1 || gSet[0] != godoCompanies[0] {
		t.Errorf("godo account.account.company_ids = %v, want [%d]", gSet, godoCompanies[0])
	}
	if len(oSet) != 1 || oSet[0] != refCompanies[0] {
		t.Errorf("reference account.account.company_ids = %v, want [%d]", oSet, refCompanies[0])
	}
	h.logf("equivalent: account.account.company_ids round-trips one company through the junction on both sides (the reference holds one res.company, so the set cannot be exercised with a second member here)")

	// Rewriting the same set must be idempotent, not append a second membership.
	h.writeModelRPC(t, "godo", "account.account", gAccount, map[string]interface{}{
		"company_ids": []interface{}{[]interface{}{6, 0, []interface{}{godoCompanies[0]}}},
	})
	h.writeModelRPC(t, "reference", "account.account", oAccount, map[string]interface{}{
		"company_ids": []interface{}{[]interface{}{6, 0, []interface{}{refCompanies[0]}}},
	})
	gSet2 := m2m(h.readModelRPC(t, "godo", "account.account", gAccount, []interface{}{"company_ids"})["company_ids"])
	oSet2 := m2m(h.readModelRPC(t, "reference", "account.account", oAccount, []interface{}{"company_ids"})["company_ids"])
	if len(gSet2) != 1 || gSet2[0] != godoCompanies[0] {
		t.Errorf("godo account.account.company_ids after rewrite = %v, want [%d]", gSet2, godoCompanies[0])
	}
	if len(oSet2) != 1 || oSet2[0] != refCompanies[0] {
		t.Errorf("reference account.account.company_ids after rewrite = %v, want [%d]", oSet2, refCompanies[0])
	}
}
