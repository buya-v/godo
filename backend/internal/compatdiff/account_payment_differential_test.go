package compatdiff

import (
	"sort"
	"testing"
)

// accountPaymentLine is the normalised shape the two journal-entry lines of a
// payment's move are compared on: the account code, the debit/credit pair and
// the partner label.
type accountPaymentLine struct {
	accountCode string
	debit       float64
	credit      float64
	partner     string
}

// TestAccountPaymentDifferential posts the same inbound customer payment of
// 100 on BNK1 for the same ZQ7Diff partner against godo and the pinned Odoo 18
// reference, then compares the payment state, its journal entry's state and
// each line's account code, debit, credit and partner. It also pins
// action_cancel and action_draft, which the reference allows from the posted
// state and which the fixture uses to undo what it created.
//
// This is slice 1 of APP-ACC-001 (the account.payment model and a posted
// payment's balanced journal entry). The register-payment wizard and
// reconciliation are slice 2 and are deliberately out of scope here.
func TestAccountPaymentDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	const partnerName = seedPrefix + " Payment Customer"
	gPartner := h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": partnerName})
	oPartner := h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": partnerName})

	var gPayment, oPayment int64
	t.Cleanup(func() {
		h.cleanupAccountPayment(t, "godo", &gPayment, gPartner)
		h.cleanupAccountPayment(t, "reference", &oPayment, oPartner)
	})

	gJournal := h.accountPaymentJournalID(t, "godo", "BNK1")
	oJournal := h.accountPaymentJournalID(t, "reference", "BNK1")

	// Both sides accept the same minimal create values; each fills the
	// outstanding / destination accounts and company from its defaults.
	createPayment := func(side string, partner, journal int64) int64 {
		return h.createModelRPC(t, side, "account.payment", map[string]interface{}{
			"partner_id":   partner,
			"journal_id":   journal,
			"payment_type": "inbound",
			"partner_type": "customer",
			"amount":       100.0,
			"date":         "2026-09-14",
		})
	}
	gPayment = createPayment("godo", gPartner, gJournal)
	oPayment = createPayment("reference", oPartner, oJournal)

	// A fresh payment is draft and has no journal entry on either system.
	for _, side := range []string{"godo", "reference"} {
		id := gPayment
		if side == "reference" {
			id = oPayment
		}
		if state := h.accountPaymentState(t, side, id); state != "draft" {
			t.Fatalf("%s payment %d state after create = %q, want draft", side, id, state)
		}
		if move := h.accountPaymentMoveID(t, side, id); move != 0 {
			t.Fatalf("%s payment %d move_id after create = %d, want none", side, id, move)
		}
	}

	h.godoExecuteKWRequired(t, "account.payment", "action_post", gPayment)
	h.odooExecuteKWRequired(t, "account.payment", "action_post", oPayment)

	gState := h.accountPaymentState(t, "godo", gPayment)
	oState := h.accountPaymentState(t, "reference", oPayment)
	if gState != "in_process" || oState != "in_process" {
		t.Fatalf("payment state after action_post: godo %q, reference %q, want in_process on both", gState, oState)
	}

	gMove := h.accountPaymentMoveID(t, "godo", gPayment)
	oMove := h.accountPaymentMoveID(t, "reference", oPayment)
	if gMove == 0 || oMove == 0 {
		t.Fatalf("payment move_id after action_post: godo %d, reference %d, want a move on both", gMove, oMove)
	}

	gMoveState := cfString(h.accountPaymentField(t, "godo", "account.move", gMove, "state"))
	oMoveState := cfString(h.accountPaymentField(t, "reference", "account.move", oMove, "state"))
	if gMoveState != oMoveState {
		t.Errorf("payment move state diverges: godo %q != reference %q", gMoveState, oMoveState)
	}
	if gMoveState != "posted" {
		t.Errorf("payment move state = %q, want posted", gMoveState)
	}

	gLines := h.accountPaymentLines(t, "godo", gMove)
	oLines := h.accountPaymentLines(t, "reference", oMove)
	if len(gLines) != 2 || len(oLines) != 2 {
		t.Fatalf("payment move lines: godo %d, reference %d, want 2 on both", len(gLines), len(oLines))
	}
	sort.Slice(gLines, func(i, j int) bool { return gLines[i].accountCode < gLines[j].accountCode })
	sort.Slice(oLines, func(i, j int) bool { return oLines[i].accountCode < oLines[j].accountCode })
	for i := range gLines {
		g, o := gLines[i], oLines[i]
		if g.accountCode != o.accountCode {
			t.Errorf("line %d account code: godo %q != reference %q", i, g.accountCode, o.accountCode)
		}
		if g.debit != o.debit || g.credit != o.credit {
			t.Errorf("line %d debit/credit: godo %v/%v != reference %v/%v",
				i, g.debit, g.credit, o.debit, o.credit)
		}
		if g.partner != o.partner {
			t.Errorf("line %d partner: godo %q != reference %q", i, g.partner, o.partner)
		}
		if g.partner == "" {
			t.Errorf("line %d partner is empty; the payment's partner should be on the line", i)
		}
	}
	// The two lines must be the liquidity/outstanding line and its receivable
	// counterpart, and the entry must balance.
	if gLines[0].accountCode == gLines[1].accountCode {
		t.Errorf("both payment lines landed on account %q", gLines[0].accountCode)
	}
	var debit, credit float64
	for _, line := range gLines {
		debit += line.debit
		credit += line.credit
	}
	if debit != credit {
		t.Errorf("payment entry does not balance: debit %v != credit %v", debit, credit)
	}

	// action_cancel is allowed from the posted state on both systems: the
	// payment becomes canceled and its move is cancelled.
	h.godoExecuteKWRequired(t, "account.payment", "action_cancel", gPayment)
	h.odooExecuteKWRequired(t, "account.payment", "action_cancel", oPayment)
	if gState, oState = h.accountPaymentState(t, "godo", gPayment), h.accountPaymentState(t, "reference", oPayment); gState != "canceled" || oState != "canceled" {
		t.Errorf("payment state after action_cancel: godo %q, reference %q, want canceled on both", gState, oState)
	}
	gMoveState = cfString(h.accountPaymentField(t, "godo", "account.move", gMove, "state"))
	oMoveState = cfString(h.accountPaymentField(t, "reference", "account.move", oMove, "state"))
	if gMoveState != oMoveState || gMoveState != "cancel" {
		t.Errorf("payment move state after action_cancel: godo %q, reference %q, want cancel on both", gMoveState, oMoveState)
	}

	// action_draft returns the payment and its move to draft on both systems,
	// and the payment keeps pointing at its move.
	h.godoExecuteKWRequired(t, "account.payment", "action_draft", gPayment)
	h.odooExecuteKWRequired(t, "account.payment", "action_draft", oPayment)
	if gState, oState = h.accountPaymentState(t, "godo", gPayment), h.accountPaymentState(t, "reference", oPayment); gState != "draft" || oState != "draft" {
		t.Errorf("payment state after action_draft: godo %q, reference %q, want draft on both", gState, oState)
	}
	gMoveState = cfString(h.accountPaymentField(t, "godo", "account.move", gMove, "state"))
	oMoveState = cfString(h.accountPaymentField(t, "reference", "account.move", oMove, "state"))
	if gMoveState != oMoveState || gMoveState != "draft" {
		t.Errorf("payment move state after action_draft: godo %q, reference %q, want draft on both", gMoveState, oMoveState)
	}
	if gMoveNow := h.accountPaymentMoveID(t, "godo", gPayment); gMoveNow != gMove {
		t.Errorf("godo payment move_id after action_draft = %d, want the retained move %d", gMoveNow, gMove)
	}
	if oMoveNow := h.accountPaymentMoveID(t, "reference", oPayment); oMoveNow != oMove {
		t.Errorf("reference payment move_id after action_draft = %d, want the retained move %d", oMoveNow, oMove)
	}
}

// accountPaymentSearchRead runs one search_read over JSON-RPC on the chosen
// side and returns the record list.
func (h *diffHarness) accountPaymentSearchRead(t *testing.T, side, model string, domain, fields []interface{}) []map[string]interface{} {
	t.Helper()
	return asRecordList(t, side+" search_read "+model,
		h.callModelRPC(t, side, model, "search_read", []interface{}{domain, fields}))
}

// accountPaymentField reads one field of one record on the chosen side.
func (h *diffHarness) accountPaymentField(t *testing.T, side, model string, id int64, field string) interface{} {
	t.Helper()
	return h.readModelRPC(t, side, model, id, []interface{}{field})[field]
}

// accountPaymentJournalID resolves the single journal with the given code.
func (h *diffHarness) accountPaymentJournalID(t *testing.T, side, code string) int64 {
	t.Helper()
	rows := h.accountPaymentSearchRead(t, side, "account.journal",
		[]interface{}{[]interface{}{"code", "=", code}},
		[]interface{}{"id", "code"})
	if len(rows) != 1 {
		t.Fatalf("%s account.journal %s search_read returned %d rows, want 1", side, code, len(rows))
	}
	return asInt64(rows[0]["id"])
}

// accountPaymentState reads a payment's state.
func (h *diffHarness) accountPaymentState(t *testing.T, side string, id int64) string {
	t.Helper()
	return cfString(h.accountPaymentField(t, side, "account.payment", id, "state"))
}

// accountPaymentMoveID reads a payment's move_id as an id, or 0 when unset.
func (h *diffHarness) accountPaymentMoveID(t *testing.T, side string, id int64) int64 {
	t.Helper()
	return m2oIDOrZero(h.accountPaymentField(t, side, "account.payment", id, "move_id"))
}

// accountPaymentLines reads the move's lines and resolves each account code and
// partner label so both systems can be compared on the same normalised shape.
func (h *diffHarness) accountPaymentLines(t *testing.T, side string, moveID int64) []accountPaymentLine {
	t.Helper()
	rows := h.accountPaymentSearchRead(t, side, "account.move.line",
		[]interface{}{[]interface{}{"move_id", "=", moveID}},
		[]interface{}{"account_id", "debit", "credit", "partner_id"})
	lines := make([]accountPaymentLine, 0, len(rows))
	for _, row := range rows {
		accountID := m2oIDOrZero(row["account_id"])
		debit, debitOK := numericFrom(row["debit"])
		credit, creditOK := numericFrom(row["credit"])
		if !debitOK || !creditOK {
			t.Fatalf("%s account.move.line debit/credit not numeric: %#v", side, row)
		}
		line := accountPaymentLine{
			debit:   debit,
			credit:  credit,
			partner: accountPaymentM2OName(row["partner_id"]),
		}
		if accountID != 0 {
			line.accountCode = cfString(h.accountPaymentField(t, side, "account.account", accountID, "code"))
		}
		lines = append(lines, line)
	}
	return lines
}

// accountPaymentM2OName extracts the label from a many2one cell ([id, name]).
func accountPaymentM2OName(value interface{}) string {
	if pair, ok := value.([]interface{}); ok && len(pair) >= 2 {
		return cfString(pair[1])
	}
	return ""
}

// cleanupAccountPayment removes one payment and its partner even when the test
// failed mid-flight. The reference can only delete a draft or canceled payment,
// so a posted one is cancelled first; unlink then removes the payment and its
// journal entry on both systems. Everything is best effort.
func (h *diffHarness) cleanupAccountPayment(t *testing.T, side string, payment *int64, partner int64) {
	t.Helper()
	if *payment != 0 {
		state := h.accountPaymentState(t, side, *payment)
		move := h.accountPaymentMoveID(t, side, *payment)
		if state != "draft" && state != "canceled" {
			h.accountPaymentCallBestEffort(t, side, "account.payment", "action_cancel", *payment)
		}
		h.deleteModelRPC(t, side, "account.payment", *payment)
		if move != 0 {
			h.deleteModelRPC(t, side, "account.move", move)
		}
		*payment = 0
	}
	if partner != 0 {
		h.deleteModelRPC(t, side, "res.partner", partner)
	}
}

// accountPaymentCallBestEffort runs one method on the chosen side and logs,
// rather than fails, when it raises.
func (h *diffHarness) accountPaymentCallBestEffort(t *testing.T, side, model, method string, id int64) {
	t.Helper()
	if side == "godo" {
		if _, err := h.godoRPC(t, model, method, []interface{}{[]interface{}{id}}, nil); err != nil {
			h.logf("godo %s.%s(%d) failed: %v", model, method, id, err)
		}
		return
	}
	if err := h.odoo.ExecuteKW(h.ctx, model, method, []interface{}{[]interface{}{id}}, nil, nil); err != nil {
		h.logf("reference %s.%s(%d) failed: %v", model, method, id, err)
	}
}
