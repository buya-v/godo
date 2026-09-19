package compatdiff

import (
	"fmt"
	"strconv"
	"testing"
	"time"
)

// TestAccountPaymentRegisterDifferential pins APP-ACC-001 slice 2: the
// account.payment.register wizard the web client opens from a posted invoice
// and the reconciliation it performs. The reference creates and posts an
// account.payment, links the invoice's receivable line to the payment's
// receivable counterpart line with an account.partial.reconcile row, and
// recomputes the invoice's amount_residual / payment_state from those rows.
//
// Two scenarios are run on both systems against the same ZQ7Diff customer:
// a full payment of 100 and a partial payment of 40 on a fresh 100 invoice.
// The probe of the pinned reference recorded the values this test pins:
//   - full 100: one partial of 100, invoice paid / residual 0, payment paid
//   - partial 40: one partial of 40, invoice partial / residual 60, payment
//     in_process
//
// APP-ACC-001b measures account.move.payment_state at each step on both
// systems. The pinned reference took exactly two values through this flow:
// not_paid after the invoice is posted and no payment exists yet, then paid
// (full) / partial (partial) after account.payment.register's
// action_create_payments creates, posts and reconciles the payment. The
// register call posts the payment internally, so there is no separately
// observable registered-but-unposted step. in_payment is NOT produced by the
// pinned reference: community account.move._get_invoice_in_payment_state()
// returns 'paid', and the 'in_payment' override lives in the enterprise
// account_accountant module, which is not installed and must not be installed
// for a probe. Modelled as a still-open divergence rather than copied.
//
// The reference's wizard is opened with context active_model=account.move and
// active_ids=[invoice]; godo accepts the same call shape (godo's transient
// model registers default_get from that context). The wizard is created with
// payment_date, journal_id=BNK1 and amount, then action_create_payments is
// called, exactly as the web client does.
func TestAccountPaymentRegisterDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.payment.register") ||
		!h.godoHasModel(t, "account.partial.reconcile") ||
		!h.godoHasModel(t, "sale.advance.payment.inv") ||
		!h.godoHasModel(t, "account.move") {
		t.Skip("godo does not expose the register-payment models; skipping account.payment.register differential")
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-RegisterPay-Customer-%s", seedPrefix, suffix)
	productName := fmt.Sprintf("%s-RegisterPay-Service-%s", seedPrefix, suffix)

	var (
		gPartner, gProduct, oPartner, oProduct  int64
		gSeedAccount, gSeedJournal, gReceivable int64
		gWizards, oWizards                      []int64
		gPayments, oPayments                    []int64
		gMoves, oMoves                          []int64
		gOrders, oOrders, gLines, oLines        []int64
	)

	t.Cleanup(func() {
		// The register wizard is transient on both systems; the reference only
		// allows unlink with the same active-records context, so it is best
		// effort and any leftover is reported by the caller's scan.
		for _, id := range gWizards {
			h.deleteModelRPC(t, "godo", "account.payment.register", id)
		}
		for _, id := range oWizards {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment.register", "unlink", id)
		}
		for _, id := range gPayments {
			h.accountPaymentCallBestEffort(t, "godo", "account.payment", "action_cancel", id)
			h.deleteModelRPC(t, "godo", "account.payment", id)
		}
		for _, id := range oPayments {
			h.accountPaymentCallBestEffort(t, "reference", "account.payment", "action_cancel", id)
			h.deleteModelRPC(t, "reference", "account.payment", id)
		}
		for _, id := range gMoves {
			h.godoExecuteKW(t, "account.move.line", "unlink", []interface{}{h.godoInvoiceLineIDs(t, id, false)}, nil)
			h.deleteModelRPC(t, "godo", "account.move", id)
		}
		for _, id := range oMoves {
			// The reference only unlinks a draft entry, so a posted invoice is
			// reset first; without this every run left its invoices, their
			// orders and their partner on the shared reference.
			h.accountPaymentCallBestEffort(t, "reference", "account.move", "button_draft", id)
			h.odooUnlinkModel(t, "account.move", id)
		}
		for _, id := range gOrders {
			h.godoExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		for _, id := range oOrders {
			h.odooExecuteKW(t, "sale.order", "action_cancel", []interface{}{[]interface{}{id}},
				map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}})
		}
		for _, id := range gLines {
			h.deleteModelRPC(t, "godo", "sale.order.line", id)
		}
		for _, id := range oLines {
			h.deleteModelRPC(t, "reference", "sale.order.line", id)
		}
		for _, id := range gOrders {
			h.deleteModelRPC(t, "godo", "sale.order", id)
		}
		for _, id := range oOrders {
			h.deleteModelRPC(t, "reference", "sale.order", id)
		}
		if gSeedJournal != 0 {
			h.deleteModelRPC(t, "godo", "account.journal", gSeedJournal)
		}
		if gSeedAccount != 0 {
			h.deleteModelRPC(t, "godo", "account.account", gSeedAccount)
		}
		if gReceivable != 0 {
			h.deleteModelRPC(t, "godo", "account.account", gReceivable)
		}
		if gProduct != 0 {
			h.godoArchiveModel(t, "product.product", gProduct)
		}
		if oProduct != 0 {
			h.odooArchiveModel(t, "product.product", oProduct)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
			// The shared helper detaches the wizard rows this test created: the
			// reference grants no group unlink on account.payment.register, so
			// the rows cannot be deleted through RPC until Odoo's transient
			// vacuum ages them out. If the unlink still failed for another
			// reason, archive the partner so no active ZQ7 partner is left
			// behind.
			var remaining int64
			if err := h.odoo.ExecuteKW(h.ctx, "res.partner", "search_count",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", oPartner}}}, nil, &remaining); err == nil && remaining > 0 {
				t.Errorf("reference ZQ7 partner %d still present after the shared delete helper", oPartner)
				h.odooArchiveModel(t, "res.partner", oPartner)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it for the product lines (the register flow itself
	// uses the receivable and outstanding accounts the accounting module
	// seeds).
	if len(h.godoSearchRecords(t, "account.journal", []interface{}{[]interface{}{"type", "=", "sale"}}, []interface{}{"id"}, 1, "id asc")) == 0 {
		gSeedAccount = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7P" + suffix[len(suffix)-6:], "name": seedPrefix + " Register Product Sales " + suffix,
			"account_type": "income",
		})
		gSeedJournal = h.godoCreateModel(t, "account.journal", map[string]interface{}{
			"name": seedPrefix + " Register Invoices " + suffix, "code": "ZP" + suffix[len(suffix)-5:],
			"type": "sale", "default_account_id": gSeedAccount,
		})
	}
	if len(h.godoSearchRecords(t, "account.account",
		[]interface{}{[]interface{}{"account_type", "=", "asset_receivable"}},
		[]interface{}{"id"}, 1, "id asc")) == 0 {
		gReceivable = h.godoCreateModel(t, "account.account", map[string]interface{}{
			"code": "ZQ7R" + suffix[len(suffix)-5:], "name": seedPrefix + " Register Receivable " + suffix,
			"account_type": "asset_receivable",
		})
	}

	gPartner = h.godoCreate(t, map[string]interface{}{"name": customer})
	oPartner = h.odooCreate(t, map[string]interface{}{"name": customer})
	gProduct = h.godoCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})
	oProduct = h.odooCreateModel(t, "product.product", map[string]interface{}{"name": productName, "type": "service"})

	// createInvoice drives each side's own invoice step and posts the result,
	// returning the posted invoice's move id and the order/line ids it built.
	createInvoice := func(side string, order int64) (moveID int64) {
		t.Helper()
		if side == "godo" {
			wizard := h.createModelRPC(t, "godo", "sale.advance.payment.inv", map[string]interface{}{
				"sale_order_ids": []interface{}{[]interface{}{6, 0, []interface{}{order}}}, "advance_payment_method": "delivered",
			})
			if _, class, err := h.godoExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
				[]interface{}{[]interface{}{wizard}}, nil); err != nil || class != nil {
				t.Fatalf("godo create_invoices: %v %+v", err, class)
			}
		} else {
			ctx := map[string]interface{}{"context": map[string]interface{}{
				"active_model": "sale.order", "active_ids": []interface{}{order}, "active_id": order,
			}}
			raw, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create",
				[]interface{}{map[string]interface{}{"advance_payment_method": "delivered"}}, ctx)
			if err != nil || class != nil {
				t.Fatalf("reference sale.advance.payment.inv create: %v %+v", err, class)
			}
			if _, class, err := h.odooExecuteKW(t, "sale.advance.payment.inv", "create_invoices",
				[]interface{}{[]interface{}{firstID(raw)}}, ctx); err != nil || class != nil {
				t.Fatalf("reference create_invoices: %v %+v", err, class)
			}
		}
		orderName := cfString(h.accountPaymentField(t, side, "sale.order", order, "name"))
		rows := h.accountPaymentSearchRead(t, side, "account.move",
			[]interface{}{[]interface{}{"invoice_origin", "=", orderName}},
			[]interface{}{"id", "move_type", "state"})
		if len(rows) != 1 {
			t.Fatalf("%s: invoice search returned %d rows, want 1", side, len(rows))
		}
		moveID = asInt64(rows[0]["id"])
		if side == "godo" {
			h.godoExecuteKWRequired(t, "account.move", "action_post", moveID)
		} else {
			h.odooExecuteKWRequired(t, "account.move", "action_post", moveID)
		}
		return moveID
	}

	// register opens the wizard the way the web client does and runs
	// action_create_payments, returning the created payment id.
	register := func(side string, invoice, journal int64, amount float64) (paymentID int64) {
		t.Helper()
		ctx := map[string]interface{}{
			"active_model": "account.move", "active_ids": []interface{}{invoice}, "active_id": invoice,
		}
		values := map[string]interface{}{
			"payment_date": "2026-09-14", "journal_id": journal, "amount": amount,
		}
		raw := h.callModelRPCContext(t, side, "account.payment.register", "create",
			[]interface{}{values}, ctx)
		wizardID := firstID(raw)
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
		if got := cfString(fields["res_model"]); got != "account.payment" {
			t.Errorf("%s register action res_model = %q, want account.payment", side, got)
		}
		paymentID = asInt64(fields["res_id"])
		if paymentID == 0 {
			t.Fatalf("%s register action returned no res_id: %#v", side, fields)
		}
		// The wizard's action_create_payments creates, posts and reconciles the
		// payment in one call (the reference's _post_payments then
		// _reconcile_payments), so the payment is already posted here and there
		// is no separately observable registered-but-not-posted state.
		if moveState := cfString(h.accountPaymentField(t, side, "account.move",
			h.accountPaymentMoveID(t, side, paymentID), "state")); moveState != "posted" {
			t.Errorf("%s register: payment %d journal entry state = %q, want posted", side, paymentID, moveState)
		}
		return paymentID
	}

	// verifyScenario asserts the reference's recorded values on one system and
	// that the single partial links the invoice's receivable line (debit) to
	// the payment's counterpart line (credit on the payment's move).
	verifyScenario := func(label, side string, invoice, payment int64, amount, wantResidual float64, wantInvoiceState, wantPaymentState string) {
		t.Helper()
		gotInvoiceState := cfString(h.accountPaymentField(t, side, "account.move", invoice, "payment_state"))
		if gotInvoiceState != wantInvoiceState {
			t.Errorf("%s %s invoice payment_state = %q, want %q", label, side, gotInvoiceState, wantInvoiceState)
		}
		residual := cfNumeric(t, h.accountPaymentField(t, side, "account.move", invoice, "amount_residual"))
		if residual != wantResidual {
			t.Errorf("%s %s invoice amount_residual = %v, want %v", label, side, residual, wantResidual)
		}
		gotPaymentState := h.accountPaymentState(t, side, payment)
		if gotPaymentState != wantPaymentState {
			t.Errorf("%s %s payment state = %q, want %q", label, side, gotPaymentState, wantPaymentState)
		}
		paymentAmount := cfNumeric(t, h.accountPaymentField(t, side, "account.payment", payment, "amount"))
		if paymentAmount != amount {
			t.Errorf("%s %s payment amount = %v, want %v", label, side, paymentAmount, amount)
		}

		lineIDs := invoiceLineIDList(t, h, side, invoice)
		if len(lineIDs) == 0 {
			t.Fatalf("%s %s invoice %d has no lines", label, side, invoice)
		}
		partials := h.accountPaymentSearchRead(t, side, "account.partial.reconcile",
			[]interface{}{"|",
				[]interface{}{"debit_move_id", "in", lineIDs},
				[]interface{}{"credit_move_id", "in", lineIDs}},
			[]interface{}{"debit_move_id", "credit_move_id", "amount"})
		if len(partials) != 1 {
			t.Fatalf("%s %s: invoice %d has %d partial reconciles, want 1", label, side, invoice, len(partials))
		}
		partial := partials[0]
		if got := cfNumeric(t, partial["amount"]); got != amount {
			t.Errorf("%s %s partial amount = %v, want %v", label, side, got, amount)
		}
		debitLine := m2oIDOrZero(partial["debit_move_id"])
		creditLine := m2oIDOrZero(partial["credit_move_id"])
		if debitLine == 0 || creditLine == 0 {
			t.Fatalf("%s %s partial has no debit/credit line: %#v", label, side, partial)
		}
		paymentMove := h.accountPaymentMoveID(t, side, payment)
		if paymentMove == 0 {
			t.Fatalf("%s %s payment %d has no journal entry to reconcile", label, side, payment)
		}
		if move := h.moveOfLine(t, side, debitLine); move != invoice {
			t.Errorf("%s %s partial debit line %d belongs to move %d, want the invoice %d", label, side, debitLine, move, invoice)
		}
		if move := h.moveOfLine(t, side, creditLine); move != paymentMove {
			t.Errorf("%s %s partial credit line %d belongs to move %d, want the payment move %d", label, side, creditLine, move, paymentMove)
		}
	}

	oJournal := h.accountPaymentJournalID(t, "reference", "BNK1")
	gJournal := h.accountPaymentJournalID(t, "godo", "BNK1")

	// paymentStateStep reads the invoice's account.move.payment_state on both
	// systems at one step and asserts the two agree and equal want. APP-ACC-001b
	// measured the pinned reference live through this flow and recorded every
	// value the field takes: not_paid after the invoice is posted, then paid
	// (full) / partial (partial payment) once account.payment.register's
	// action_create_payments has posted and reconciled the payment. in_payment
	// is never produced by the pinned reference: account.move
	// ._get_invoice_in_payment_state() returns 'paid' in the community account
	// module, and the 'in_payment' override belongs to the enterprise
	// account_accountant module, which is not installed on the reference and
	// must not be installed for a probe.
	paymentStateStep := func(label string, gInvoice, oInvoice int64, want string) {
		t.Helper()
		gState := cfString(h.accountPaymentField(t, "godo", "account.move", gInvoice, "payment_state"))
		oState := cfString(h.accountPaymentField(t, "reference", "account.move", oInvoice, "payment_state"))
		if gState != oState {
			t.Errorf("%s: godo payment_state = %q, reference = %q", label, gState, oState)
		}
		if gState != want {
			t.Errorf("%s: payment_state = %q, want %q", label, gState, want)
		}
	}

	// Scenario 1: full payment of 100 on a fresh 100 invoice.
	gOrder := h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder := h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLine := h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrder, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
	})
	oLine := h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrder, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrders, oOrders = append(gOrders, gOrder), append(oOrders, oOrder)
	gLines, oLines = append(gLines, gLine), append(oLines, oLine)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrder, oOrder)
	gInvoice := createInvoice("godo", gOrder)
	oInvoice := createInvoice("reference", oOrder)
	gMoves, oMoves = append(gMoves, gInvoice), append(oMoves, oInvoice)

	paymentStateStep("full payment: before the payment", gInvoice, oInvoice, "not_paid")

	gPayment := register("godo", gInvoice, gJournal, 100.0)
	oPayment := register("reference", oInvoice, oJournal, 100.0)
	gPayments, oPayments = append(gPayments, gPayment), append(oPayments, oPayment)

	paymentStateStep("full payment: after the payment is posted and reconciled", gInvoice, oInvoice, "paid")

	verifyScenario("full payment", "godo", gInvoice, gPayment, 100.0, 0.0, "paid", "paid")
	verifyScenario("full payment", "reference", oInvoice, oPayment, 100.0, 0.0, "paid", "paid")

	// Scenario 2: partial payment of 40 on a fresh 100 invoice.
	gOrderB := h.godoCreateModel(t, "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrderB := h.odooCreateModel(t, "sale.order", map[string]interface{}{"partner_id": oPartner})
	gLineB := h.godoCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": gOrderB, "product_id": gProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
	})
	oLineB := h.odooCreateModel(t, "sale.order.line", map[string]interface{}{
		"order_id": oOrderB, "product_id": oProduct, "product_uom_qty": 1.0, "price_unit": 100.0,
		"tax_id": []interface{}{[]interface{}{6, 0, []interface{}{}}},
	})
	gOrders, oOrders = append(gOrders, gOrderB), append(oOrders, oOrderB)
	gLines, oLines = append(gLines, gLineB), append(oLines, oLineB)
	h.runPickingMethod(t, "sale.order", "action_confirm", gOrderB, oOrderB)
	gInvoiceB := createInvoice("godo", gOrderB)
	oInvoiceB := createInvoice("reference", oOrderB)
	gMoves, oMoves = append(gMoves, gInvoiceB), append(oMoves, oInvoiceB)

	paymentStateStep("partial payment: before the payment", gInvoiceB, oInvoiceB, "not_paid")

	gPaymentB := register("godo", gInvoiceB, gJournal, 40.0)
	oPaymentB := register("reference", oInvoiceB, oJournal, 40.0)
	gPayments, oPayments = append(gPayments, gPaymentB), append(oPayments, oPaymentB)

	paymentStateStep("partial payment: after the payment is posted and reconciled", gInvoiceB, oInvoiceB, "partial")

	verifyScenario("partial payment", "godo", gInvoiceB, gPaymentB, 40.0, 60.0, "partial", "in_process")
	verifyScenario("partial payment", "reference", oInvoiceB, oPaymentB, 40.0, 60.0, "partial", "in_process")
}

// callModelRPCContext is callModelRPC with an execute_kw context, the shape the
// register wizard is opened with.
func (h *diffHarness) callModelRPCContext(t *testing.T, side, model, method string, args []interface{}, context map[string]interface{}) interface{} {
	t.Helper()
	kwargs := map[string]interface{}{"context": context}
	if side == "godo" {
		result, err := h.godoRPC(t, model, method, args, kwargs)
		if err != nil {
			t.Fatalf("godo %s.%s failed: %v", model, method, err)
		}
		return result
	}
	var result interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, method, args, kwargs, &result); err != nil {
		t.Fatalf("reference %s.%s failed: %v", model, method, err)
	}
	return result
}

// invoiceLineIDList returns a move's line ids in a shape search domains accept.
func invoiceLineIDList(t *testing.T, h *diffHarness, side string, moveID int64) []interface{} {
	t.Helper()
	rows := h.accountPaymentSearchRead(t, side, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", moveID}},
		[]interface{}{"id"})
	ids := make([]interface{}, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, asInt64(row["id"]))
	}
	return ids
}

// moveOfLine resolves the move a line belongs to.
func (h *diffHarness) moveOfLine(t *testing.T, side string, lineID int64) int64 {
	t.Helper()
	return m2oIDOrZero(h.accountPaymentField(t, side, "account.move.line", lineID, "move_id"))
}

// cfNumeric accepts both JSON numbers and the numeric strings godo's JSON-RPC
// may return for a NUMERIC-backed value.
func cfNumeric(t *testing.T, value interface{}) float64 {
	t.Helper()
	if number, ok := numericFrom(value); ok {
		return number
	}
	if text := cfString(value); text != "" {
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			return number
		}
	}
	t.Fatalf("value %#v is not numeric", value)
	return 0
}
