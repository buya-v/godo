package compatdiff

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestSaleInvoiceDifferential covers the invoice step of APP-SALE-001's
// quotation to order to delivery/invoice scenario. In the pinned reference the
// sale.advance.payment.inv wizard's create_invoices turns a confirmed order into
// one draft customer invoice (move_type out_invoice) whose origin is the order
// name, with one product line per order line, and records the invoiced
// quantity on the order line. A second call finds nothing left to invoice and
// raises UserError instead of invoicing again.
//
// Every invoice line is compared, including the reference's balancing
// payment_term line: it lands on the receivable account and debits the invoice
// total, while the product line credits the income account with its subtotal,
// so the move's debits equal its credits.
//
// Services keep the scenario free of stock moves, and the reference line's
// default tax is cleared as TestSaleLifecycleDifferential does, because godo
// has no account.tax. Both sides' wizards now carry sale_order_ids as a
// many2many; the reference fills it from the create call's active_ids context
// while godo writes the field from the create values, so a caller must pass
// the order explicitly (recorded divergence, see the field-shape assertion
// below).
func TestSaleInvoiceDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.advance.payment.inv") || !h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose sale.advance.payment.inv and account.move; skipping sale invoice differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-SaleInvoice-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-SaleInvoice-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, gOrder, gLine, gAccount, gJournal, gReceivable int64
		oPartner, oProduct, oOrder, oLine                                  int64
		gInvoices, oInvoices                                               []int64
		gOrderB, gLineB, oOrderB, oLineB                                   int64
		gOrderC, gLineC, oOrderC, oLineC                                   int64
		gOrderD, gLineD, oOrderD, oLineD                                   int64
	)
	t.Cleanup(func() {
		for _, id := range gInvoices {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, id, false)}, nil)
			h.godoDeleteModel(t, "account.move", id)
		}
		for _, id := range oInvoices {
			h.odooUnlinkModel(t, "account.move", id)
		}
		// A confirmed order's plain action_cancel returns the cancel wizard on
		// both systems, so cleanup takes the direct path.
		for _, id := range []int64{gOrder, gOrderB, gOrderC, gOrderD} {
			if id != 0 {
				h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}
		for _, id := range []int64{oOrder, oOrderB, oOrderC, oOrderD} {
			if id != 0 {
				h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}},
					map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}, {"sale.order.line", gLineB}, {"sale.order", gOrderB}, {"sale.order.line", gLineC}, {"sale.order", gOrderC}, {"sale.order.line", gLineD}, {"sale.order", gOrderD}, {"account.journal", gJournal}, {"account.account", gAccount}, {"account.account", gReceivable}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}, {"sale.order.line", oLineB}, {"sale.order", oOrderB}, {"sale.order.line", oLineC}, {"sale.order", oOrderC}, {"sale.order.line", oLineD}, {"sale.order", oOrderD}} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.godoDeleteModel(t, "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.odooUnlinkModel(t, "res.partner", oPartner)
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it for the product lines, and a receivable account
	// for the invoice's balancing payment_term line.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7" + suffix[len(suffix)-6:], "name": seedPrefix + " Product Sales " + suffix,
			"account_type": "income",
		})
		gJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Customer Invoices " + suffix, "code": "Z" + suffix[len(suffix)-4:],
			"type": "sale", "default_account_id": gAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Account Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0, "tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderName, oOrderName := h.godoOrderName(t, gOrder), h.odooOrderName(t, oOrder)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	h.compareInvoiceLineState(t, "confirmed order", gLine, oLine, 0, "to invoice")

	// APP-SALE-001f: the wizard's order field must have the reference's
	// shape, not godo's former sale_order_id many2one. Measured on the pinned
	// reference through fields_get: sale_order_ids is a many2many to
	// sale.order, string 'Sale Order', required false, store true; sale_order_id
	// does not exist. The reference is not required, so godo keeps no required
	// constraint (recorded choice); a wizard with no order still fails at
	// create_invoices time.
	wizardShape := func(side, field string) map[string]interface{} {
		t.Helper()
		result := h.callModelRPC(t, side, "sale.advance.payment.inv", "fields_get", []interface{}{
			[]interface{}{field},
			[]interface{}{"type", "relation", "string", "required", "store"},
		})
		all, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s sale.advance.payment.inv.fields_get returned %T, want an object keyed by field name", side, result)
		}
		def, ok := all[field].(map[string]interface{})
		if !ok {
			t.Fatalf("%s sale.advance.payment.inv has no %s field: %v", side, field, all)
		}
		return def
	}
	for _, side := range []string{"godo", "reference"} {
		def := wizardShape(side, "sale_order_ids")
		for field, want := range map[string]interface{}{
			"type": "many2many", "relation": "sale.order", "string": "Sale Order",
			"required": false, "store": true,
		} {
			if got := def[field]; got != want {
				t.Errorf("%s sale.advance.payment.inv.sale_order_ids.%s = %v, want %v", side, field, got, want)
			}
		}
		absent := h.callModelRPC(t, side, "sale.advance.payment.inv", "fields_get", []interface{}{
			[]interface{}{"sale_order_id"}, []interface{}{"type"},
		})
		if all, ok := absent.(map[string]interface{}); ok {
			if _, found := all["sale_order_id"]; found {
				t.Errorf("%s sale.advance.payment.inv still exposes sale_order_id", side)
			}
		}
	}

	// Step 1: the regular invoice. Each side drives its own wizard shape. The
	// wizard is created through execute_kw on both sides: the reference's own
	// JSON-RPC create carries the many2many command list, and godo's JSON-RPC
	// create accepts it (its REST create validates many2many as a scalar ID,
	// which is a general surface divergence recorded in MATRIX APP-SALE-001,
	// not something this slice asserts away).
	var gWizard int64
	if raw, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{
			"sale_order_ids":         []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}},
			"advance_payment_method": "delivered",
		}}, nil); err != nil || class != nil {
		t.Fatalf("godo sale.advance.payment.inv create: %v %+v", err, class)
	} else {
		gWizard = firstID(raw)
	}
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizard}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices: %v %+v", err, class)
	}
	odooContext := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	var oWizard int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
	} else {
		oWizard = firstID(raw)
	}
	// Read the wizard's order link back on both sides, the shape a client
	// receives. The reference derives it from the create context: its field is
	// declared default=lambda self: self.env.context.get('active_ids'), and the
	// 'Create invoice(s)' action stores context {} (measured via ir_act_window),
	// so there is no default_* key -- the client supplies active_ids and the
	// wizard fills sale_order_ids from it. godo registers no such field default;
	// a caller must pass sale_order_ids explicitly. That create-shape difference
	// is recorded, not asserted away: this only requires each wizard to carry
	// the one order it was opened for.
	for _, wizard := range []struct {
		side  string
		id    int64
		order int64
	}{{"godo", gWizard, gOrder}, {"reference", oWizard, oOrder}} {
		record := h.readModelRPC(t, wizard.side, "sale.advance.payment.inv", wizard.id, []interface{}{"sale_order_ids"})
		ids, ok := record["sale_order_ids"].([]interface{})
		if !ok || len(ids) != 1 || asInt64(ids[0]) != wizard.order {
			t.Errorf("%s wizard sale_order_ids = %v, want [%d] (reference defaults from context active_ids, godo from the create payload)",
				wizard.side, record["sale_order_ids"], wizard.order)
		}
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizard}}, odooContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices: %v %+v", err, class)
	}

	headerFields := []interface{}{"id", "move_type", "state", "partner_id", "invoice_origin", "amount_untaxed", "amount_total"}
	gMoves := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, headerFields, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": headerFields}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move: %v", err)
	}
	for _, m := range gMoves {
		gInvoices = append(gInvoices, asInt64(m["id"]))
	}
	for _, m := range oMoves {
		oInvoices = append(oInvoices, asInt64(m["id"]))
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("invoices for the order: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	g, o := gMoves[0], oMoves[0]
	for _, field := range []string{"move_type", "state"} {
		if g[field] != o[field] {
			t.Errorf("invoice %s diverges: godo %v, reference %v", field, g[field], o[field])
		}
	}
	if o["move_type"] != "out_invoice" || o["state"] != "draft" {
		t.Errorf("reference invoice is %v/%v, want out_invoice/draft", o["move_type"], o["state"])
	}
	if m2oIDOrZero(g["partner_id"]) != gPartner || m2oIDOrZero(o["partner_id"]) != oPartner {
		t.Errorf("invoice partner: godo %v (want %d), reference %v (want %d)", g["partner_id"], gPartner, o["partner_id"], oPartner)
	}
	for _, field := range []string{"amount_untaxed", "amount_total"} {
		gv, _ := numericFrom(g[field])
		ov, _ := numericFrom(o[field])
		if gv != 20 || ov != 20 {
			t.Errorf("invoice %s: godo %v, reference %v, want 20 on both", field, g[field], o[field])
		}
	}

	// Step 2: every invoice line, including the reference's balancing
	// payment_term line on the receivable account. The product line carries
	// the order line's product, quantity and unit price and credits the income
	// account with its subtotal; the payment_term line carries no product and
	// debits the receivable account with the invoice total, so the move's
	// debits equal its credits.
	lineFields := []interface{}{"display_type", "account_id", "debit", "credit", "balance", "product_id", "quantity", "price_unit"}
	gLines := h.godoSearchRecords(t, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", gInvoices[0]}},
		lineFields, 10, "id asc")
	var oLines []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"move_id", "=", oInvoices[0]}}},
		map[string]interface{}{"fields": lineFields}, &oLines); err != nil {
		t.Fatalf("reference search_read account.move.line: %v", err)
	}
	wantTypes := []string{"product", "payment_term"}
	if len(gLines) != len(wantTypes) || len(oLines) != len(wantTypes) {
		t.Fatalf("invoice lines: godo %d, reference %d, want %d (product + payment term)", len(gLines), len(oLines), len(wantTypes))
	}
	gDebits, gCredits, oDebits, oCredits := 0.0, 0.0, 0.0, 0.0
	for i, wantType := range wantTypes {
		g, o := gLines[i], oLines[i]
		if g["display_type"] != wantType || o["display_type"] != wantType {
			t.Errorf("invoice line %d display_type: godo %v, reference %v, want %s", i, g["display_type"], o["display_type"], wantType)
			continue
		}
		for _, field := range []string{"debit", "credit", "balance", "quantity", "price_unit"} {
			gv, gok := numericFrom(g[field])
			ov, ook := numericFrom(o[field])
			if !gok || !ook || gv != ov {
				t.Errorf("invoice %s line %s diverges: godo %v, reference %v", wantType, field, g[field], o[field])
			}
			switch field {
			case "debit":
				gDebits += gv
				oDebits += ov
			case "credit":
				gCredits += gv
				oCredits += ov
			}
		}
	}
	if gDebits != gCredits {
		t.Errorf("godo invoice does not balance: debits %v != credits %v", gDebits, gCredits)
	}
	if oDebits != oCredits {
		t.Errorf("reference invoice does not balance: debits %v != credits %v", oDebits, oCredits)
	}
	// The product line references the order line's product; the payment-term
	// line references none on either side.
	if m2oIDOrZero(gLines[0]["product_id"]) != gProduct || m2oIDOrZero(oLines[0]["product_id"]) != oProduct {
		t.Errorf("invoice line product: godo %v (want %d), reference %v (want %d)", gLines[0]["product_id"], gProduct, oLines[0]["product_id"], oProduct)
	}
	if pid := m2oIDOrZero(gLines[1]["product_id"]); pid != 0 {
		t.Errorf("godo payment-term line carries product %d, want none", pid)
	}
	if pid := m2oIDOrZero(oLines[1]["product_id"]); pid != 0 {
		t.Errorf("reference payment-term line carries product %d, want none", pid)
	}
	// The product line credits the income account; the payment-term line
	// debits the receivable account. godo's account_type now carries the
	// reference's Odoo 18 account_type names directly (APP-ACC-001q).
	if got := h.godoAccountRole(t, gLines[0]["account_id"]); got != "income" {
		t.Errorf("godo product line account account_type = %q, want income", got)
	}
	if got := h.odooAccountRole(t, oLines[0]["account_id"]); got != "income" {
		t.Errorf("reference product line account_type = %q, want income", got)
	}
	if got := h.godoAccountRole(t, gLines[1]["account_id"]); got != "asset_receivable" {
		t.Errorf("godo payment-term line account account_type = %q, want receivable", got)
	}
	if got := h.odooAccountRole(t, oLines[1]["account_id"]); got != "asset_receivable" {
		t.Errorf("reference payment-term line account_type = %q, want asset_receivable", got)
	}
	t.Logf("equivalent: draft invoice carries the product line plus the receivable payment_term line and balances on both systems")
	h.compareInvoiceLineState(t, "invoiced order", gLine, oLine, 2, "invoiced")

	// Step 3: post the draft invoice on both systems. The reference's
	// account.move.action_post calls _post(soft=False): it validates the draft
	// state and the balance, numbers an unnamed move from its journal's
	// sequence, stamps invoice_date with today when the draft left it empty,
	// exposes the computed payment_state / amount_residual and writes
	// state 'posted', returning False. godo's account.move registers action_post
	// for that slice.
	if raw, class, err := h.godoExecuteKW(t, "account.move", "action_post",
		[]interface{}{[]interface{}{gInvoices[0]}}, nil); err != nil || class != nil {
		t.Fatalf("godo account.move action_post: %v %+v", err, class)
	} else if raw != false {
		t.Errorf("godo account.move action_post returned %v, want false", raw)
	}
	if raw, class, err := h.odooExecuteKW(t, "account.move", "action_post",
		[]interface{}{[]interface{}{oInvoices[0]}}, nil); err != nil || class != nil {
		t.Fatalf("reference account.move action_post: %v %+v", err, class)
	} else if raw != false {
		t.Errorf("reference account.move action_post returned %v, want false", raw)
	}

	postedFields := []string{"state", "name", "invoice_date", "payment_state", "amount_residual", "amount_total"}
	gPosted := h.godoMoveFields(t, gInvoices[0], postedFields)
	oPosted := h.odooMoveFields(t, oInvoices[0], postedFields)
	if gPosted["state"] != "posted" || oPosted["state"] != "posted" {
		t.Fatalf("invoice state after action_post: godo %v, reference %v, want posted on both", gPosted["state"], oPosted["state"])
	}
	gName, _ := gPosted["name"].(string)
	oName, _ := oPosted["name"].(string)
	sequenceName := regexp.MustCompile(`^[A-Z0-9]+/\d{4}/\d{5}$`)
	if !sequenceName.MatchString(oName) {
		t.Errorf("reference invoice name %q, want the journal-sequence form <code>/<year>/<5 digits>", oName)
	}
	if !sequenceName.MatchString(gName) {
		t.Errorf("godo invoice name %q, want the journal-sequence form <code>/<year>/<5 digits>", gName)
	}
	gJournalID := m2oIDOrZero(h.godoRecordField(t, "account.move", gInvoices[0], "journal_id"))
	if gJournalID != 0 {
		gJournalCode, _ := h.godoRecordField(t, "account.journal", gJournalID, "code").(string)
		if !strings.HasPrefix(gName, gJournalCode+"/") {
			t.Errorf("godo invoice name %q does not start with its journal code %q", gName, gJournalCode)
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	for _, side := range []struct {
		name   string
		posted map[string]interface{}
	}{{"godo", gPosted}, {"reference", oPosted}} {
		if side.posted["invoice_date"] != today {
			t.Errorf("%s invoice_date after posting = %v, want today %s", side.name, side.posted["invoice_date"], today)
		}
		if side.posted["payment_state"] != "not_paid" {
			t.Errorf("%s payment_state after posting = %v, want not_paid", side.name, side.posted["payment_state"])
		}
		residual, _ := numericFrom(side.posted["amount_residual"])
		total, _ := numericFrom(side.posted["amount_total"])
		if residual != 20 || total != 20 {
			t.Errorf("%s amount_residual %v / amount_total %v after posting, want 20 / 20", side.name, side.posted["amount_residual"], side.posted["amount_total"])
		}
	}
	if gPosted["invoice_date"] != oPosted["invoice_date"] || gPosted["payment_state"] != oPosted["payment_state"] {
		t.Errorf("posted invoice header diverges: godo %v/%v, reference %v/%v",
			gPosted["invoice_date"], gPosted["payment_state"], oPosted["invoice_date"], oPosted["payment_state"])
	}

	// Posting leaves the lines as the draft had them: the same product and
	// balancing payment_term lines with the same accounts and amounts.
	gPostedLines := h.godoSearchRecords(t, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", gInvoices[0]}}, lineFields, 10, "id asc")
	var oPostedLines []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"move_id", "=", oInvoices[0]}}},
		map[string]interface{}{"fields": lineFields}, &oPostedLines); err != nil {
		t.Fatalf("reference search_read posted account.move.line: %v", err)
	}
	if len(gPostedLines) != len(gLines) || len(oPostedLines) != len(oLines) {
		t.Fatalf("posted invoice lines: godo %d, reference %d, want %d each", len(gPostedLines), len(oPostedLines), len(gLines))
	}
	for i := range gPostedLines {
		if gPostedLines[i]["display_type"] != gLines[i]["display_type"] ||
			m2oIDOrZero(gPostedLines[i]["account_id"]) != m2oIDOrZero(gLines[i]["account_id"]) {
			t.Errorf("godo posted line %d changed identity: %v/%v, was %v/%v", i,
				gPostedLines[i]["display_type"], gPostedLines[i]["account_id"], gLines[i]["display_type"], gLines[i]["account_id"])
		}
		for _, field := range []string{"debit", "credit", "balance"} {
			gv, _ := numericFrom(gPostedLines[i][field])
			gd, _ := numericFrom(gLines[i][field])
			if gv != gd {
				t.Errorf("godo posted line %d %s = %v, want the draft's %v", i, field, gPostedLines[i][field], gLines[i][field])
			}
			ov, _ := numericFrom(oPostedLines[i][field])
			od, _ := numericFrom(oLines[i][field])
			if ov != od {
				t.Errorf("reference posted line %d %s = %v, want the draft's %v", i, field, oPostedLines[i][field], oLines[i][field])
			}
		}
	}
	// The invoice was already counted as invoiced while draft, so posting does
	// not change the order line's quantity or status.
	h.compareInvoiceLineState(t, "posted order", gLine, oLine, 2, "invoiced")
	t.Logf("equivalent: action_post numbers the invoice %q, stamps invoice_date %s, exposes not_paid / 20 and posts it on both systems", gName, today)

	// Step 4: a second action_post finds the invoice no longer a draft and
	// raises the reference's UserError on both systems.
	_, gSecondClass, err := h.godoExecuteKW(t, "account.move", "action_post",
		[]interface{}{[]interface{}{gInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("godo second action_post transport failure: %v", err)
	}
	_, oSecondClass, err := h.odooExecuteKW(t, "account.move", "action_post",
		[]interface{}{[]interface{}{oInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("reference second action_post transport failure: %v", err)
	}
	if oSecondClass == nil || oSecondClass.Name != userErrorClass {
		t.Fatalf("reference second action_post: class %+v, want %s", oSecondClass, userErrorClass)
	}
	if gSecondClass == nil || gSecondClass.Name != oSecondClass.Name {
		t.Errorf("second action_post: godo class %+v, want %s like the reference", gSecondClass, oSecondClass.Name)
	}
	for _, class := range []*rpcErrorClass{gSecondClass, oSecondClass} {
		if !strings.Contains(class.Message, " must be in draft.") {
			t.Errorf("second action_post message %q, want the reference's must-be-in-draft wording", class.Message)
		}
	}
	t.Logf("equivalent: action_post on the already posted invoice raises %s on both systems", oSecondClass.Name)

	// Step 5: nothing is left to invoice, so a second wizard is refused on both
	// systems rather than invoicing the order twice.
	gRaw, gCreateClass, createErr := h.godoExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{
			"sale_order_ids":         []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}},
			"advance_payment_method": "delivered",
		}}, nil)
	if createErr != nil {
		t.Fatalf("godo second wizard create transport failure: %v", createErr)
	}
	if gCreateClass != nil {
		t.Fatalf("godo second wizard create: %+v", gCreateClass)
	}
	gWizard2 := firstID(gRaw)
	_, gClass, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizard2}}, nil)
	if err != nil {
		t.Fatalf("godo second create_invoices transport failure: %v", err)
	}
	var oClass *rpcErrorClass
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContext); err != nil {
		t.Fatalf("reference second wizard create transport failure: %v", err)
	} else if class != nil {
		oClass = class
	} else {
		_, oClass, err = h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{firstID(raw)}}, odooContext)
		if err != nil {
			t.Fatalf("reference second create_invoices transport failure: %v", err)
		}
	}
	if oClass == nil || oClass.Name != userErrorClass {
		t.Fatalf("reference second invoice: class %+v, want %s", oClass, userErrorClass)
	}
	if gClass == nil || gClass.Name != oClass.Name {
		t.Fatalf("second invoice: godo class %+v, want %s like the reference", gClass, oClass.Name)
	}
	if n := len(h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, []interface{}{"id"}, 10, "id asc")); n != 1 {
		t.Errorf("godo invoices after the refused second call = %d, want 1", n)
	}
	t.Logf("equivalent: a fully invoiced order refuses a second invoice with %s on both systems", oClass.Name)

	// Step 6: cancelling the confirmed order only cancels its draft invoices
	// (the reference's _action_cancel filters self.invoice_ids to draft and
	// calls button_cancel). This invoice is posted, so it keeps its state and
	// the quantity it invoiced stays on the order line: the line stays at
	// 2 / 'invoiced' rather than dropping to 0 / 'no'.
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("godo sale.order action_cancel: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}},
		map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}); err != nil || class != nil {
		t.Fatalf("reference sale.order action_cancel: %v %+v", err, class)
	}
	gInvoiceState, _ := h.godoRecordField(t, "account.move", gInvoices[0], "state").(string)
	oInvoiceState, _ := h.odooRecordField(t, "account.move", oInvoices[0], "state").(string)
	if oInvoiceState != "posted" {
		t.Fatalf("reference invoice after cancelling the order is %q, want posted (the draft-only filter leaves it alone)", oInvoiceState)
	}
	if gInvoiceState != oInvoiceState {
		t.Errorf("posted invoice state after cancelling the order diverges: godo %q, reference %q", gInvoiceState, oInvoiceState)
	}
	gOrderState, _ := h.godoRecordField(t, "sale.order", gOrder, "state").(string)
	oOrderState, _ := h.odooRecordField(t, "sale.order", oOrder, "state").(string)
	if oOrderState != "cancel" || gOrderState != oOrderState {
		t.Errorf("order state after cancel: godo %q, reference %q, want cancel on both", gOrderState, oOrderState)
	}
	// The posted invoice keeps its quantity, but a cancelled order's lines
	// have nothing to invoice, so invoice_status reads no on both systems.
	h.compareInvoiceLineState(t, "posted invoice after cancelled order", gLine, oLine, 2, "no")
	t.Logf("equivalent: cancelling the order leaves its posted invoice and the quantity it invoiced untouched on both systems")

	// Step 7: button_cancel now accepts a posted invoice. The reference resets
	// it to draft with button_draft and then writes state 'cancel'; godo's
	// account.move.button_cancel does the same reset before cancelling.
	if raw, class, err := h.godoExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{gInvoices[0]}}, nil); err != nil {
		t.Fatalf("godo account.move button_cancel on a posted invoice: %v", err)
	} else if class != nil {
		t.Errorf("godo account.move button_cancel on a posted invoice raised %+v, want success", class)
	} else if raw != nil {
		t.Errorf("godo account.move button_cancel on a posted invoice returned %v, want null (the reference returns None)", raw)
	}
	if raw, class, err := h.odooExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{oInvoices[0]}}, nil); err != nil {
		t.Fatalf("reference account.move button_cancel on a posted invoice: %v", err)
	} else if class != nil {
		t.Errorf("reference account.move button_cancel on a posted invoice raised %+v, want success", class)
	} else if raw != nil {
		t.Errorf("reference account.move button_cancel on a posted invoice returned %v, want null (the reference returns None)", raw)
	}
	gCancelled, _ := h.godoRecordField(t, "account.move", gInvoices[0], "state").(string)
	oCancelled, _ := h.odooRecordField(t, "account.move", oInvoices[0], "state").(string)
	if oCancelled != "cancel" {
		t.Fatalf("reference button_cancel on a posted invoice left state %q, want cancel", oCancelled)
	}
	if gCancelled != oCancelled {
		t.Errorf("button_cancel on a posted invoice: godo state %q, reference %q", gCancelled, oCancelled)
	}
	// Cancelling the invoice is a move state change, so the reference's stored
	// compute recomputes the order line from its remaining non-cancelled linked
	// invoice lines: qty_invoiced drops to 0. The order was already cancelled,
	// so invoice_status is 'no' rather than 'to invoice'. godo recomputes the
	// same way from the sale_order_line_invoice_rel link its create_invoices
	// wrote.
	h.compareInvoiceLineState(t, "cancelled invoice", gLine, oLine, 0, "no")
	t.Logf("equivalent: button_cancel on a posted invoice drops the linked order line's qty_invoiced on both systems")

	// Step 8: the registered account.move.button_cancel keeps the reference's
	// guard: a move that is no longer a draft is refused with the same UserError
	// class and message.
	_, gBtnClass, err := h.godoExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{gInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("godo account.move button_cancel transport failure: %v", err)
	}
	_, oBtnClass, err := h.odooExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{oInvoices[0]}}, nil)
	if err != nil {
		t.Fatalf("reference account.move button_cancel transport failure: %v", err)
	}
	if oBtnClass == nil || oBtnClass.Name != userErrorClass {
		t.Fatalf("reference button_cancel on a cancelled invoice: class %+v, want %s", oBtnClass, userErrorClass)
	}
	if gBtnClass == nil || gBtnClass.Name != oBtnClass.Name {
		t.Errorf("button_cancel on a cancelled invoice: godo class %+v, want %s like the reference", gBtnClass, oBtnClass.Name)
	}
	for _, class := range []*rpcErrorClass{gBtnClass, oBtnClass} {
		if !strings.Contains(class.Message, "Only draft journal entries") {
			t.Errorf("button_cancel message %q, want the reference's draft-only wording", class.Message)
		}
	}
	t.Logf("equivalent: button_cancel resets and cancels a posted invoice, then refuses a second call as a non-draft on both systems")

	// Step 9: a draft invoice is cancelled with its order. The reference's
	// _action_cancel runs button_cancel on the order's draft invoices before it
	// writes state 'cancel', and the cancelled invoice's quantity leaves
	// qty_invoiced. The first invoice is posted before its order is cancelled,
	// so a second order keeps the draft path pinned.
	gOrderB = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrderB = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLineB = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderB, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 10.0,
	})
	oLineB = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderB, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 10.0, "tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderBName, oOrderBName := h.godoOrderName(t, gOrderB), h.odooOrderName(t, oOrderB)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderB, oOrderB)
	gWizardB := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrderB}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizardB}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices for the draft-cancel order: %v %+v", err, class)
	}
	odooContextB := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrderB}, "active_id": oOrderB}}
	var oWizardB int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContextB); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create for the draft-cancel order: %v %+v", err, class)
	} else {
		oWizardB = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizardB}}, odooContextB); err != nil || class != nil {
		t.Fatalf("reference create_invoices for the draft-cancel order: %v %+v", err, class)
	}
	gMovesB := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderBName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMovesB []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderBName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMovesB); err != nil {
		t.Fatalf("reference search_read account.move for the draft-cancel order: %v", err)
	}
	for _, m := range gMovesB {
		gInvoices = append(gInvoices, asInt64(m["id"]))
	}
	for _, m := range oMovesB {
		oInvoices = append(oInvoices, asInt64(m["id"]))
	}
	if len(gMovesB) != 1 || len(oMovesB) != 1 {
		t.Fatalf("invoices for the draft-cancel order: godo %d, reference %d, want 1 each", len(gMovesB), len(oMovesB))
	}
	h.compareInvoiceLineState(t, "draft-invoiced order", gLineB, oLineB, 1, "invoiced")
	directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrderB}}, directCancel); err != nil || class != nil {
		t.Fatalf("godo sale.order action_cancel for the draft-cancel order: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrderB}}, directCancel); err != nil || class != nil {
		t.Fatalf("reference sale.order action_cancel for the draft-cancel order: %v %+v", err, class)
	}
	gDraftState, _ := h.godoRecordField(t, "account.move", asInt64(gMovesB[0]["id"]), "state").(string)
	oDraftState, _ := h.odooRecordField(t, "account.move", asInt64(oMovesB[0]["id"]), "state").(string)
	if oDraftState != "cancel" {
		t.Fatalf("reference draft invoice after cancelling its order is %q, want cancel", oDraftState)
	}
	if gDraftState != oDraftState {
		t.Errorf("draft invoice state after cancelling its order: godo %q, reference %q", gDraftState, oDraftState)
	}
	h.compareInvoiceLineState(t, "cancelled draft-invoiced order", gLineB, oLineB, 0, "no")
	t.Logf("equivalent: cancelling an order cancels its draft invoice and clears qty_invoiced / invoice_status on both systems")

	// Step 10: cancelling an invoice directly while its order stays confirmed,
	// then invoicing again. The reference's button_cancel is a move state change,
	// so its stored compute recomputes the order line from its linked
	// non-cancelled invoice lines: the cancelled invoice's quantity leaves
	// qty_invoiced and the line reads 0 / 'to invoice'. create_invoices then
	// finds the quantity invoiceable again and links a fresh draft invoice,
	// restoring 2 / 'invoiced' while the cancelled link stays in place. godo
	// writes the link in create_invoices and recomputes on button_cancel, so the
	// same sequence holds.
	gOrderC = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrderC = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLineC = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderC, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLineC = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderC, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0, "tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderCName, oOrderCName := h.godoOrderName(t, gOrderC), h.odooOrderName(t, oOrderC)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderC, oOrderC)
	h.compareInvoiceLineState(t, "direct-cancel order confirmed", gLineC, oLineC, 0, "to invoice")

	// (a) invoice the confirmed order.
	gWizardC := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrderC}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizardC}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices for the direct-cancel order: %v %+v", err, class)
	}
	odooContextC := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrderC}, "active_id": oOrderC}}
	var oWizardC int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContextC); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create for the direct-cancel order: %v %+v", err, class)
	} else {
		oWizardC = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizardC}}, odooContextC); err != nil || class != nil {
		t.Fatalf("reference create_invoices for the direct-cancel order: %v %+v", err, class)
	}
	gMovesC := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderCName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMovesC []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderCName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMovesC); err != nil {
		t.Fatalf("reference search_read account.move for the direct-cancel order: %v", err)
	}
	if len(gMovesC) != 1 || len(oMovesC) != 1 {
		t.Fatalf("invoices for the direct-cancel order: godo %d, reference %d, want 1 each", len(gMovesC), len(oMovesC))
	}
	gInvoiceC, oInvoiceC := asInt64(gMovesC[0]["id"]), asInt64(oMovesC[0]["id"])
	gInvoices = append(gInvoices, gInvoiceC)
	oInvoices = append(oInvoices, oInvoiceC)
	if _, class, err := h.godoExecuteKW(t, "account.move", "action_post", []interface{}{[]interface{}{gInvoiceC}}, nil); err != nil || class != nil {
		t.Fatalf("godo action_post for the direct-cancel order: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "account.move", "action_post", []interface{}{[]interface{}{oInvoiceC}}, nil); err != nil || class != nil {
		t.Fatalf("reference action_post for the direct-cancel order: %v %+v", err, class)
	}
	h.compareInvoiceLineState(t, "direct-cancel order invoiced", gLineC, oLineC, 2, "invoiced")

	// (b) cancel that invoice directly, with the order still confirmed.
	if _, class, err := h.godoExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{gInvoiceC}}, nil); err != nil || class != nil {
		t.Fatalf("godo button_cancel for the direct-cancel order: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "account.move", "button_cancel", []interface{}{[]interface{}{oInvoiceC}}, nil); err != nil || class != nil {
		t.Fatalf("reference button_cancel for the direct-cancel order: %v %+v", err, class)
	}
	h.compareInvoiceLineState(t, "directly cancelled invoice", gLineC, oLineC, 0, "to invoice")

	// (c) invoice again: the cancelled invoice no longer counts, so the ordered
	// quantity is invoiceable once more and a new draft is linked.
	gWizardC2 := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrderC}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizardC2}}, nil); err != nil || class != nil {
		t.Fatalf("godo re-invoice for the direct-cancel order: %v %+v", err, class)
	}
	var oWizardC2 int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContextC); err != nil || class != nil {
		t.Fatalf("reference re-invoice wizard create for the direct-cancel order: %v %+v", err, class)
	} else {
		oWizardC2 = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizardC2}}, odooContextC); err != nil || class != nil {
		t.Fatalf("reference re-invoice for the direct-cancel order: %v %+v", err, class)
	}
	gMovesC2 := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderCName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMovesC2 []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderCName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMovesC2); err != nil {
		t.Fatalf("reference search_read account.move after re-invoicing: %v", err)
	}
	if len(gMovesC2) != 2 || len(oMovesC2) != 2 {
		t.Fatalf("invoices after re-invoicing the direct-cancel order: godo %d, reference %d, want 2 each", len(gMovesC2), len(oMovesC2))
	}
	for _, m := range gMovesC2 {
		if id := asInt64(m["id"]); id != gInvoiceC {
			gInvoices = append(gInvoices, id)
		}
	}
	for _, m := range oMovesC2 {
		if id := asInt64(m["id"]); id != oInvoiceC {
			oInvoices = append(oInvoices, id)
		}
	}
	h.compareInvoiceLineState(t, "direct-cancel order re-invoiced", gLineC, oLineC, 2, "invoiced")

	// The link is the many2many behind both directions: the cancelled
	// invoice's product line still points at the order line through
	// sale_line_ids, and the order line lists both the cancelled and the new
	// invoice line through invoice_lines. The link is read per line rather than
	// searched by sale_line_ids: godo's ORM cannot filter a many2many domain
	// (a recorded gap outside this capability).
	gCancelledProduct := h.godoInvoiceLineIDs(t, gInvoiceC, true)
	oCancelledProduct := h.odooInvoiceLineIDs(t, oInvoiceC, true)
	if len(gCancelledProduct) != 1 || len(oCancelledProduct) != 1 {
		t.Errorf("cancelled invoice product lines: godo %d, reference %d, want 1 each", len(gCancelledProduct), len(oCancelledProduct))
	} else {
		gLinks := linkedCount(h.godoRecordField(t, "account.move.line", asInt64(gCancelledProduct[0]), "sale_line_ids"))
		oLinks := linkedCount(h.odooRecordField(t, "account.move.line", asInt64(oCancelledProduct[0]), "sale_line_ids"))
		if gLinks != 1 || oLinks != 1 {
			t.Errorf("cancelled invoice product line sale_line_ids: godo %d, reference %d, want the order line on each", gLinks, oLinks)
		}
	}
	if n := linkedCount(h.godoRecordField(t, "sale.order.line", gLineC, "invoice_lines")); n != 2 {
		t.Errorf("godo sale.order.line invoice_lines after re-invoicing = %d entries, want the cancelled and the new line", n)
	}
	if n := linkedCount(h.odooRecordField(t, "sale.order.line", oLineC, "invoice_lines")); n != 2 {
		t.Errorf("reference sale.order.line invoice_lines after re-invoicing = %d entries, want the cancelled and the new line", n)
	}
	t.Logf("equivalent: directly cancelling an invoice while its order stays confirmed recomputes qty_invoiced and re-invoicing links a fresh draft on both systems")

	// Step 11: unlinking a draft invoice. The move's unlink cascades its
	// invoice lines and, through sale_order_line_invoice_rel's ON DELETE
	// CASCADE, the link to the order line. The reference stores qty_invoiced as
	// the sum over the order line's surviving invoice_lines, so the unlinked
	// invoice's quantity drops and the order line returns to 0 / 'to invoice'.
	// godo's unlink hooks were pre-delete guards only, so its qty_invoiced used
	// to stay stale here -- account.move now has a post-delete recompute.
	gOrderD = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrderD = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLineD = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderD, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLineD = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderD, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0, "tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrderDName, oOrderDName := h.godoOrderName(t, gOrderD), h.odooOrderName(t, oOrderD)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderD, oOrderD)
	h.compareInvoiceLineState(t, "unlink-order confirmed", gLineD, oLineD, 0, "to invoice")

	gWizardD := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrderD}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizardD}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices for the unlink order: %v %+v", err, class)
	}
	odooContextD := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrderD}, "active_id": oOrderD}}
	var oWizardD int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, odooContextD); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create for the unlink order: %v %+v", err, class)
	} else {
		oWizardD = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizardD}}, odooContextD); err != nil || class != nil {
		t.Fatalf("reference create_invoices for the unlink order: %v %+v", err, class)
	}
	gMovesD := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderDName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMovesD []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderDName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMovesD); err != nil {
		t.Fatalf("reference search_read account.move for the unlink order: %v", err)
	}
	if len(gMovesD) != 1 || len(oMovesD) != 1 {
		t.Fatalf("invoices for the unlink order: godo %d, reference %d, want 1 each", len(gMovesD), len(oMovesD))
	}
	gInvoiceD, oInvoiceD := asInt64(gMovesD[0]["id"]), asInt64(oMovesD[0]["id"])
	if gMovesD[0]["state"] != "draft" || oMovesD[0]["state"] != "draft" {
		t.Fatalf("unlink-order invoice state: godo %v, reference %v, want draft on both", gMovesD[0]["state"], oMovesD[0]["state"])
	}
	h.compareInvoiceLineState(t, "unlink-order invoiced", gLineD, oLineD, 2, "invoiced")

	// Unlink the draft invoice directly on both systems, through the
	// transaction-wrapped JSON-RPC unlink that also runs the post-delete step.
	if raw, class, err := h.godoExecuteKW(t, "account.move", "unlink", []interface{}{[]interface{}{gInvoiceD}}, nil); err != nil || class != nil {
		t.Fatalf("godo account.move unlink for the unlink order: %v %+v", err, class)
	} else if raw != true {
		t.Errorf("godo account.move unlink returned %v, want true", raw)
	}
	if raw, class, err := h.odooExecuteKW(t, "account.move", "unlink", []interface{}{[]interface{}{oInvoiceD}}, nil); err != nil || class != nil {
		t.Fatalf("reference account.move unlink for the unlink order: %v %+v", err, class)
	} else if raw != true {
		t.Errorf("reference account.move unlink returned %v, want true", raw)
	}
	if left := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderDName}}, []interface{}{"id"}, 10, "id asc"); len(left) != 0 {
		t.Errorf("godo still has %d moves for the unlink order after unlink, want 0", len(left))
	}
	var oLeft []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderDName}}},
		map[string]interface{}{"fields": []interface{}{"id"}}, &oLeft); err != nil || len(oLeft) != 0 {
		t.Errorf("reference still has %d moves for the unlink order after unlink, want 0 (%v)", len(oLeft), err)
	}
	h.compareInvoiceLineState(t, "draft invoice unlinked", gLineD, oLineD, 0, "to invoice")
	if n := linkedCount(h.godoRecordField(t, "sale.order.line", gLineD, "invoice_lines")); n != 0 {
		t.Errorf("godo sale.order.line invoice_lines after unlinking its draft invoice = %d entries, want none", n)
	}
	if n := linkedCount(h.odooRecordField(t, "sale.order.line", oLineD, "invoice_lines")); n != 0 {
		t.Errorf("reference sale.order.line invoice_lines after unlinking its draft invoice = %d entries, want none", n)
	}
	t.Logf("equivalent: unlinking a draft invoice drops its quantity and returns the order line to 0 / 'to invoice' on both systems")
}

// TestSaleLockedOrderWriteDifferential covers the two APP-SALE-001b divergences
// the ledger records for the locked flag: the reference's locked-order write
// guard on sale.order.line and _action_cancel cancelling the order's draft
// invoices.
//
// Scenario 1: action_lock flips sale.order.locked to true, and a
// sale.order.line.write that changes a protected field on a locked order is
// refused with UserError naming the modified fields' labels (here
// "Quantity"). godo accepted that write before this slice. The reference still
// allows a write of a field it does not protect (discount) and writes on the
// order itself, so godo must keep allowing those.
//
// Scenario 2: cancelling a confirmed order that has a draft invoice cancels
// the invoice too. Each side's invoice state is read before and after the
// cancel.
func TestSaleLockedOrderWriteDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "sale.order") || !h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose sale.order and account.move; skipping locked-order differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-LockedWrite-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-LockedWrite-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, gOrder, gLine, gAccount, gJournal, gReceivable int64
		oPartner, oProduct, oOrder, oLine                                  int64
		gInvoice, oInvoice                                                 int64
	)
	t.Cleanup(func() {
		if gInvoice != 0 {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, gInvoice, false)}, nil)
			h.godoDeleteModel(t, "account.move", gInvoice)
		}
		if oInvoice != 0 {
			h.odooUnlinkModel(t, "account.move", oInvoice)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", gLine}, {"sale.order", gOrder}, {"account.journal", gJournal}, {"account.account", gAccount}, {"account.account", gReceivable}} {
			if record.id != 0 {
				h.godoDeleteModel(t, record.model, record.id)
			}
		}
		for _, record := range []struct {
			model string
			id    int64
		}{{"sale.order.line", oLine}, {"sale.order", oOrder}} {
			if record.id != 0 {
				h.odooUnlinkModel(t, record.model, record.id)
			}
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.godoDeleteModel(t, "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.odooUnlinkModel(t, "res.partner", oPartner)
		}
	})

	// Seed a sale journal and receivable account when godo's database has no
	// chart, as TestSaleInvoiceDifferential does.
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7" + suffix[len(suffix)-6:], "name": seedPrefix + " Locked Sales " + suffix,
			"account_type": "income",
		})
		gJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Locked Invoices " + suffix, "code": "Z" + suffix[len(suffix)-4:],
			"type": "sale", "default_account_id": gAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Locked Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	gOrder = h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine = h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
	})
	oLine = h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 2.0, "price_unit": 10.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)

	// --- Scenario 1: a locked order refuses its protected line writes -------
	h.runPickingMethod(t, "sale.order", "action_lock", gOrder, oOrder)
	gLocked := h.rpcReadFields(t, true, "sale.order", gOrder, "locked")["locked"]
	oLocked := h.rpcReadFields(t, false, "sale.order", oOrder, "locked")["locked"]
	if gLocked != true || oLocked != true {
		t.Fatalf("action_lock result: godo locked=%v, reference locked=%v, want true on both", gLocked, oLocked)
	}

	const lockedWriteMessage = "It is forbidden to modify the following fields in a locked order:\nQuantity"
	_, gClass, err := h.godoExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{gLine}, map[string]interface{}{"product_uom_qty": 3.0}}, nil)
	if err != nil {
		t.Fatalf("godo sale.order.line write on a locked order transport failure: %v", err)
	}
	_, oClass, err := h.odooExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{oLine}, map[string]interface{}{"product_uom_qty": 3.0}}, nil)
	if err != nil {
		t.Fatalf("reference sale.order.line write on a locked order transport failure: %v", err)
	}
	if oClass == nil || oClass.Name != userErrorClass {
		t.Fatalf("reference locked-order line write: class %+v, want %s", oClass, userErrorClass)
	}
	if oClass.Message != lockedWriteMessage {
		t.Errorf("reference locked-order line write message = %q, want %q", oClass.Message, lockedWriteMessage)
	}
	if gClass == nil || gClass.Name != oClass.Name {
		t.Errorf("locked-order line write: godo class %+v, want %s like the reference", gClass, oClass.Name)
	} else if gClass.Message != oClass.Message {
		t.Errorf("locked-order line write message: godo %q, reference %q", gClass.Message, oClass.Message)
	}
	gQty, _ := numericFrom(h.godoRecordField(t, "sale.order.line", gLine, "product_uom_qty"))
	oQty, _ := numericFrom(h.odooRecordField(t, "sale.order.line", oLine, "product_uom_qty"))
	if gQty != 2 || oQty != 2 {
		t.Errorf("the refused write changed the quantity: godo %v, reference %v, want 2 on both", gQty, oQty)
	}

	// A field the reference does not protect stays writable on a locked order.
	if _, class, err := h.godoExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{gLine}, map[string]interface{}{"discount": 5.0}}, nil); err != nil || class != nil {
		t.Errorf("godo unprotected line write on a locked order: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{oLine}, map[string]interface{}{"discount": 5.0}}, nil); err != nil || class != nil {
		t.Errorf("reference unprotected line write on a locked order: %v %+v", err, class)
	}
	t.Logf("equivalent: a locked order refuses the protected line write and allows the unprotected one on both systems")

	// Unlocking restores the write.
	h.runPickingMethod(t, "sale.order", "action_unlock", gOrder, oOrder)
	if _, class, err := h.godoExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{gLine}, map[string]interface{}{"product_uom_qty": 3.0}}, nil); err != nil || class != nil {
		t.Errorf("godo protected line write after unlock: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order.line", "write",
		[]interface{}{[]interface{}{oLine}, map[string]interface{}{"product_uom_qty": 3.0}}, nil); err != nil || class != nil {
		t.Errorf("reference protected line write after unlock: %v %+v", err, class)
	}
	gQty, _ = numericFrom(h.godoRecordField(t, "sale.order.line", gLine, "product_uom_qty"))
	oQty, _ = numericFrom(h.odooRecordField(t, "sale.order.line", oLine, "product_uom_qty"))
	if gQty != 3 || oQty != 3 {
		t.Errorf("quantity after unlock: godo %v, reference %v, want 3 on both", gQty, oQty)
	}

	// --- Scenario 2: cancelling an order cancels its draft invoice ---------
	gWizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
		"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{gOrder}}}, "advance_payment_method": "delivered",
	})
	if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{gWizard}}, nil); err != nil || class != nil {
		t.Fatalf("godo create_invoices for the cancel step: %v %+v", err, class)
	}
	oContext := map[string]interface{}{"context": map[string]interface{}{"active_model": "sale.order", "active_ids": []interface{}{oOrder}, "active_id": oOrder}}
	var oWizard int64
	if raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
		[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, oContext); err != nil || class != nil {
		t.Fatalf("reference sale.advance.payment.inv create for the cancel step: %v %+v", err, class)
	} else {
		oWizard = firstID(raw)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices", []interface{}{[]interface{}{oWizard}}, oContext); err != nil || class != nil {
		t.Fatalf("reference create_invoices for the cancel step: %v %+v", err, class)
	}
	gOrderName, oOrderName := h.godoOrderName(t, gOrder), h.odooOrderName(t, oOrder)
	gMoves := h.godoSearchRecords(t, "account.move", []interface{}{[]interface{}{"invoice_origin", "=", gOrderName}}, []interface{}{"id", "state"}, 10, "id asc")
	var oMoves []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"invoice_origin", "=", oOrderName}}},
		map[string]interface{}{"fields": []interface{}{"id", "state"}}, &oMoves); err != nil {
		t.Fatalf("reference search_read account.move for the cancel step: %v", err)
	}
	if len(gMoves) != 1 || len(oMoves) != 1 {
		t.Fatalf("draft invoices for the cancel step: godo %d, reference %d, want 1 each", len(gMoves), len(oMoves))
	}
	gInvoice, oInvoice = asInt64(gMoves[0]["id"]), asInt64(oMoves[0]["id"])
	if gMoves[0]["state"] != "draft" || oMoves[0]["state"] != "draft" {
		t.Fatalf("invoice before cancelling its order: godo %v, reference %v, want draft on both", gMoves[0]["state"], oMoves[0]["state"])
	}
	directCancel := map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}
	if _, class, err := h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{gOrder}}, directCancel); err != nil || class != nil {
		t.Fatalf("godo action_cancel with a draft invoice: %v %+v", err, class)
	}
	if _, class, err := h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{oOrder}}, directCancel); err != nil || class != nil {
		t.Fatalf("reference action_cancel with a draft invoice: %v %+v", err, class)
	}
	gInvoiceState := h.godoRecordField(t, "account.move", gInvoice, "state")
	oInvoiceState := h.odooRecordField(t, "account.move", oInvoice, "state")
	if oInvoiceState != "cancel" {
		t.Fatalf("reference draft invoice after cancelling its order is %v, want cancel", oInvoiceState)
	}
	if gInvoiceState != oInvoiceState {
		t.Errorf("draft invoice state after cancelling its order: godo %v, reference %v", gInvoiceState, oInvoiceState)
	}
	gOrderState := h.godoRecordField(t, "sale.order", gOrder, "state")
	oOrderState := h.odooRecordField(t, "sale.order", oOrder, "state")
	if gOrderState != "cancel" || oOrderState != "cancel" {
		t.Errorf("order state after cancel: godo %v, reference %v, want cancel on both", gOrderState, oOrderState)
	}
	t.Logf("equivalent: cancelling an order cancels its draft invoice on both systems")
}

// compareInvoiceLineState asserts an order line's qty_invoiced and
// invoice_status on both systems.
func (h *diffHarness) compareInvoiceLineState(t *testing.T, step string, gLine, oLine int64, wantQty float64, wantStatus string) {
	t.Helper()
	gQty, _ := numericFrom(h.godoRecordField(t, "sale.order.line", gLine, "qty_invoiced"))
	oQty, _ := numericFrom(h.odooRecordField(t, "sale.order.line", oLine, "qty_invoiced"))
	gStatus := h.godoRecordField(t, "sale.order.line", gLine, "invoice_status")
	oStatus := h.odooRecordField(t, "sale.order.line", oLine, "invoice_status")
	if oQty != wantQty || oStatus != wantStatus {
		t.Fatalf("reference %s: qty_invoiced %v invoice_status %v, want %v / %s", step, oQty, oStatus, wantQty, wantStatus)
	}
	if gQty != oQty || gStatus != oStatus {
		t.Errorf("%s diverges: godo qty_invoiced %v invoice_status %v, reference %v / %v", step, gQty, gStatus, oQty, oStatus)
	}
}

// godoInvoiceLineIDs lists a godo invoice's lines, optionally only the product
// lines.
func (h *diffHarness) godoInvoiceLineIDs(t *testing.T, moveID int64, productOnly bool) []interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", moveID}}
	if productOnly {
		domain = append(domain, []interface{}{"display_type", "=", "product"})
	}
	ids := []interface{}{}
	for _, row := range h.godoSearchRecords(t, "account.move.line", domain, []interface{}{"id"}, 100, "id asc") {
		ids = append(ids, asInt64(row["id"]))
	}
	return ids
}

// odooInvoiceLineIDs lists a reference invoice's lines, optionally only the
// product lines, matching godoInvoiceLineIDs.
func (h *diffHarness) odooInvoiceLineIDs(t *testing.T, moveID int64, productOnly bool) []interface{} {
	t.Helper()
	domain := []interface{}{[]interface{}{"move_id", "=", moveID}}
	if productOnly {
		domain = append(domain, []interface{}{"display_type", "=", "product"})
	}
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move.line", "search_read",
		[]interface{}{domain}, map[string]interface{}{"fields": []interface{}{"id"}}, &rows); err != nil {
		t.Fatalf("reference search_read account.move.line for move %d: %v", moveID, err)
	}
	ids := []interface{}{}
	for _, row := range rows {
		ids = append(ids, asInt64(row["id"]))
	}
	return ids
}

// godoAccountRole reads the account a move line points at. Accounting
// migration 000022 moved godo's stored internal_type onto the reference's own
// account_type vocabulary and APP-ACC-001t renamed the field account_type, so
// no normalisation is needed and this reads the raw value, matching
// odooAccountRole.
func (h *diffHarness) godoAccountRole(t *testing.T, accountCell interface{}) string {
	t.Helper()
	id := m2oIDOrZero(accountCell)
	if id == 0 {
		return ""
	}
	value, _ := h.godoRecordField(t, "account.account", id, "account_type").(string)
	return value
}

// odooAccountRole reads the account_type of the account a reference move line
// points at.
func (h *diffHarness) odooAccountRole(t *testing.T, accountCell interface{}) string {
	t.Helper()
	id := m2oIDOrZero(accountCell)
	if id == 0 {
		return ""
	}
	value, _ := h.odooRecordField(t, "account.account", id, "account_type").(string)
	return value
}

// godoMoveFields reads several account.move fields through godo's JSON-RPC
// read, the Odoo-compatible wire path: godo's REST API returns date columns as
// RFC 3339 timestamps, while JSON-RPC renders them as Odoo's YYYY-MM-DD.
func (h *diffHarness) godoMoveFields(t *testing.T, id int64, fields []string) map[string]interface{} {
	t.Helper()
	return h.rpcReadFields(t, true, "account.move", id, fields...)
}

// odooMoveFields reads several account.move fields in one reference read.
func (h *diffHarness) odooMoveFields(t *testing.T, id int64, fields []string) map[string]interface{} {
	t.Helper()
	fieldList := []interface{}{}
	for _, field := range fields {
		fieldList = append(fieldList, field)
	}
	var rows []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, "account.move", "read",
		[]interface{}{[]interface{}{id}, fieldList}, nil, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("reference read account.move %d: %v (%d rows)", id, err, len(rows))
	}
	return rows[0]
}

// linkedCount is the number of ids a many2many field read carries, accepting
// both godo's list of ids and the reference's list of [id, display_name] pairs.
// A missing value reads as 0.
func linkedCount(value interface{}) int {
	list, ok := value.([]interface{})
	if !ok {
		return 0
	}
	return len(list)
}
