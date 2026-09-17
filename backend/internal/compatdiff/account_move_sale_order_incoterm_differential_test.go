package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestAccountMoveSaleOrderIncotermDifferential pins APP-ACC-001g: the four
// stored fields the pinned reference exposes to point an invoice or an order at
// account.incoterms. APP-ACC-001f added account.incoterms itself; this slice
// wires it into account.move and sale.order.
//
// The probe of the pinned reference (godo_ref_apps, admin) measured the four
// fields this test pins: account.move.invoice_incoterm_id (many2one
// account.incoterms, string "Incoterm", stored), account.move.incoterm_location
// (char, "Incoterm Location", stored), sale.order.incoterm (many2one
// account.incoterms, "Incoterm", stored) and sale.order.incoterm_location
// (char, "Incoterm Location", stored). None of the four existed in godo before
// this slice.
//
// The test has two parts. First a fields_get comparison of the four fields on
// both sides (type, relation, label and store). Second a round trip: one ZQ7
// invoice and one ZQ7 order created on both systems, an incoterm and a location
// written to each, and the value read back and compared. The reference renders
// a set many2one as [id, display_name] while godo renders it as a bare id; that
// wire-shape difference is logged as a recorded divergence, not asserted away.
//
// Defaulting an incoterm (the reference exposes a stored res.company.incoterm_id
// and a related res.config.settings.incoterm_id), propagating one from an order
// to its invoice, and any delivery/picking behaviour are deliberately NOT
// implemented here and are recorded as still open.
func TestAccountMoveSaleOrderIncotermDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.move") || !h.godoHasModel(t, "sale.order") {
		t.Skip("godo does not expose account.move/sale.order; skipping incoterm wiring differential")
	}
	if !h.odooModelInstalled("account.move") || !h.odooModelInstalled("sale.order") {
		t.Skip("pinned reference does not install account.move/sale.order; skipping incoterm wiring differential")
	}

	h.deleteSeededIncotermWiring(t)

	// --- fields_get: the stored surface of the four pointer fields ---
	type incotermFieldSpec struct {
		refType  string
		relation string
		label    string
	}
	targets := []struct {
		model  string
		fields map[string]incotermFieldSpec
	}{
		{"account.move", map[string]incotermFieldSpec{
			"invoice_incoterm_id": {"many2one", "account.incoterms", "Incoterm"},
			"incoterm_location":   {"char", "", "Incoterm Location"},
		}},
		{"sale.order", map[string]incotermFieldSpec{
			"incoterm":          {"many2one", "account.incoterms", "Incoterm"},
			"incoterm_location": {"char", "", "Incoterm Location"},
		}},
	}
	for _, target := range targets {
		gFields := h.bankStatementFieldSurface(t, "godo", target.model)
		oFields := h.bankStatementFieldSurface(t, "reference", target.model)
		for name, spec := range target.fields {
			gField, gOK := gFields[name]
			oField, oOK := oFields[name]
			if !gOK {
				t.Errorf("godo %s does not declare %s", target.model, name)
				continue
			}
			if !oOK {
				t.Errorf("reference %s does not declare %s", target.model, name)
				continue
			}
			gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField)
			if oType != spec.refType {
				t.Errorf("reference %s.%s type = %q, want %q (the probe's fixed surface moved)", target.model, name, oType, spec.refType)
			}
			if gType != oType {
				t.Errorf("%s.%s type diverges: godo %q != reference %q", target.model, name, gType, oType)
			}
			if gLabel, oLabel := bankStatementFieldString(gField), bankStatementFieldString(oField); gLabel != oLabel || gLabel != spec.label {
				t.Errorf("%s.%s label diverges: godo %q reference %q want %q", target.model, name, gLabel, oLabel, spec.label)
			}
			if spec.refType == "many2one" {
				if gRel, oRel := incotermWiringFieldRelation(gField), incotermWiringFieldRelation(oField); gRel != oRel || gRel != spec.relation {
					t.Errorf("%s.%s relation diverges: godo %q reference %q want %q", target.model, name, gRel, oRel, spec.relation)
				}
			}
			if gStore, oStore := incotermWiringFieldStore(gField), incotermWiringFieldStore(oField); gStore != oStore || !gStore {
				t.Errorf("%s.%s store diverges: godo %v reference %v want true", target.model, name, gStore, oStore)
			}
		}
		h.logBankStatementFieldDifference(t, target.model, gFields, oFields)
	}

	// --- round trip ---
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customerName := seedPrefix + "-Incoterm-Customer-" + suffix
	location := seedPrefix + " Incoterm Location " + suffix

	var (
		gPartner, oPartner             int64
		gMove, oMove                   int64
		gOrder, oOrder                 int64
		gSeededJournal, gSeededAccount int64
	)
	t.Cleanup(func() {
		if gOrder != 0 {
			h.deleteModelRPC(t, "godo", "sale.order", gOrder)
		}
		if oOrder != 0 {
			h.deleteModelRPC(t, "reference", "sale.order", oOrder)
		}
		if gMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "godo", gMove)
		}
		if oMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "reference", oMove)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
		if gSeededJournal != 0 {
			h.deleteModelRPC(t, "godo", "account.journal", gSeededJournal)
		}
		if gSeededAccount != 0 {
			h.deleteModelRPC(t, "godo", "account.account", gSeededAccount)
		}
	})

	fobID := func(side string) int64 {
		ids := h.searchIDsModel(t, side, "account.incoterms", []interface{}{[]interface{}{"code", "=", "FOB"}})
		if len(ids) != 1 {
			t.Fatalf("%s account.incoterms FOB rows = %d, want 1", side, len(ids))
		}
		return ids[0]
	}
	gFob, oFob := fobID("godo"), fobID("reference")

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customerName})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customerName})

	gAccount := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	gJournal := h.godoSaleJournalOrCreate(t, suffix, gAccount, &gSeededJournal)
	oJournal, _ := h.odooSaleJournalAndIncomeAccount(t)

	invoiceDate := time.Now().Format("2006-01-02")
	gMove = h.createModelRPC(t, "godo", "account.move", map[string]interface{}{
		"name": "/", "move_type": "out_invoice", "partner_id": gPartner,
		"journal_id": gJournal, "invoice_date": invoiceDate, "date": invoiceDate,
	})
	oMove = h.createModelRPC(t, "reference", "account.move", map[string]interface{}{
		"name": "/", "move_type": "out_invoice", "partner_id": oPartner,
		"journal_id": oJournal, "invoice_date": invoiceDate, "date": invoiceDate,
	})
	gOrder = h.createModelRPC(t, "godo", "sale.order", map[string]interface{}{"partner_id": gPartner})
	oOrder = h.createModelRPC(t, "reference", "sale.order", map[string]interface{}{"partner_id": oPartner})

	moveFields := []interface{}{"invoice_incoterm_id", "incoterm_location"}
	gBefore := h.readModelRPC(t, "godo", "account.move", gMove, moveFields)
	oBefore := h.readModelRPC(t, "reference", "account.move", oMove, moveFields)
	if got := m2oIDOrZero(gBefore["invoice_incoterm_id"]); got != 0 {
		t.Errorf("godo account.move.invoice_incoterm_id unset = %v, want unset", gBefore["invoice_incoterm_id"])
	}
	if got := m2oIDOrZero(oBefore["invoice_incoterm_id"]); got != 0 {
		t.Errorf("reference account.move.invoice_incoterm_id unset = %v, want unset", oBefore["invoice_incoterm_id"])
	}
	if truthy(gBefore["incoterm_location"]) || truthy(oBefore["incoterm_location"]) {
		t.Errorf("account.move.incoterm_location unset = godo %v / reference %v, want unset on both", gBefore["incoterm_location"], oBefore["incoterm_location"])
	}

	h.writeModelRPC(t, "godo", "account.move", gMove, map[string]interface{}{"invoice_incoterm_id": gFob, "incoterm_location": location})
	h.writeModelRPC(t, "reference", "account.move", oMove, map[string]interface{}{"invoice_incoterm_id": oFob, "incoterm_location": location})
	gAfter := h.readModelRPC(t, "godo", "account.move", gMove, moveFields)
	oAfter := h.readModelRPC(t, "reference", "account.move", oMove, moveFields)
	if got := m2oIDOrZero(gAfter["invoice_incoterm_id"]); got != gFob {
		t.Errorf("godo account.move.invoice_incoterm_id = %v, want the FOB id %d", gAfter["invoice_incoterm_id"], gFob)
	}
	if got := m2oIDOrZero(oAfter["invoice_incoterm_id"]); got != oFob {
		t.Errorf("reference account.move.invoice_incoterm_id = %v, want the FOB id %d", oAfter["invoice_incoterm_id"], oFob)
	}
	if gAfter["incoterm_location"] != location || oAfter["incoterm_location"] != location {
		t.Errorf("account.move.incoterm_location = godo %v / reference %v, want %q", gAfter["incoterm_location"], oAfter["incoterm_location"], location)
	}
	h.assertIncotermPointerTargets(t, "account.move", gFob, oFob)
	logIncotermWiringShape(t, "account.move.invoice_incoterm_id", gAfter["invoice_incoterm_id"], oAfter["invoice_incoterm_id"])

	orderFields := []interface{}{"incoterm", "incoterm_location"}
	gOrderBefore := h.readModelRPC(t, "godo", "sale.order", gOrder, orderFields)
	oOrderBefore := h.readModelRPC(t, "reference", "sale.order", oOrder, orderFields)
	if got := m2oIDOrZero(gOrderBefore["incoterm"]); got != 0 {
		t.Errorf("godo sale.order.incoterm unset = %v, want unset", gOrderBefore["incoterm"])
	}
	if got := m2oIDOrZero(oOrderBefore["incoterm"]); got != 0 {
		t.Errorf("reference sale.order.incoterm unset = %v, want unset", oOrderBefore["incoterm"])
	}
	if truthy(gOrderBefore["incoterm_location"]) || truthy(oOrderBefore["incoterm_location"]) {
		t.Errorf("sale.order.incoterm_location unset = godo %v / reference %v, want unset on both", gOrderBefore["incoterm_location"], oOrderBefore["incoterm_location"])
	}

	h.writeModelRPC(t, "godo", "sale.order", gOrder, map[string]interface{}{"incoterm": gFob, "incoterm_location": location})
	h.writeModelRPC(t, "reference", "sale.order", oOrder, map[string]interface{}{"incoterm": oFob, "incoterm_location": location})
	gOrderAfter := h.readModelRPC(t, "godo", "sale.order", gOrder, orderFields)
	oOrderAfter := h.readModelRPC(t, "reference", "sale.order", oOrder, orderFields)
	if got := m2oIDOrZero(gOrderAfter["incoterm"]); got != gFob {
		t.Errorf("godo sale.order.incoterm = %v, want the FOB id %d", gOrderAfter["incoterm"], gFob)
	}
	if got := m2oIDOrZero(oOrderAfter["incoterm"]); got != oFob {
		t.Errorf("reference sale.order.incoterm = %v, want the FOB id %d", oOrderAfter["incoterm"], oFob)
	}
	if gOrderAfter["incoterm_location"] != location || oOrderAfter["incoterm_location"] != location {
		t.Errorf("sale.order.incoterm_location = godo %v / reference %v, want %q", gOrderAfter["incoterm_location"], oOrderAfter["incoterm_location"], location)
	}
	h.assertIncotermPointerTargets(t, "sale.order", gFob, oFob)
	logIncotermWiringShape(t, "sale.order.incoterm", gOrderAfter["incoterm"], oOrderAfter["incoterm"])
}

// incotermWiringFieldRelation reads the relation out of one fields_get entry.
func incotermWiringFieldRelation(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["relation"].(string)
	return value
}

// incotermWiringFieldStore reads the store flag out of one fields_get entry.
func incotermWiringFieldStore(field interface{}) bool {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return false
	}
	value, _ := entry["store"].(bool)
	return value
}

// assertIncotermPointerTargets verifies that each side's pointer resolves to
// the FOB incoterm, so the comparison is not just an id equality within one
// database.
func (h *diffHarness) assertIncotermPointerTargets(t *testing.T, model string, gFob, oFob int64) {
	t.Helper()
	gInc := h.readModelRPC(t, "godo", "account.incoterms", gFob, []interface{}{"code", "name"})
	oInc := h.readModelRPC(t, "reference", "account.incoterms", oFob, []interface{}{"code", "name"})
	if gInc["code"] != "FOB" || oInc["code"] != "FOB" {
		t.Errorf("%s pointer target code = godo %v / reference %v, want FOB on both", model, gInc["code"], oInc["code"])
	}
	if gInc["name"] != oInc["name"] {
		t.Errorf("%s pointer target name = godo %v / reference %v", model, gInc["name"], oInc["name"])
	}
}

// logIncotermWiringShape records the many2one wire-shape difference: the
// reference returns [id, display_name], godo a bare id.
func logIncotermWiringShape(t *testing.T, field string, godoValue, referenceValue interface{}) {
	t.Helper()
	if _, referencePair := referenceValue.([]interface{}); !referencePair {
		return
	}
	if _, godoPair := godoValue.([]interface{}); !godoPair {
		t.Logf("%s shape divergence (recorded): reference reads %v, godo reads %v", field, referenceValue, godoValue)
	}
}

// deleteSeededIncotermWiring removes ZQ7-incoterm fixture rows from both sides,
// orders and moves before the partner they reference, so an interrupted run
// cannot leave a row behind on the shared reference.
func (h *diffHarness) deleteSeededIncotermWiring(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-Incoterm-"}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read", []interface{}{domain, []interface{}{"id"}}))
		for _, partner := range partners {
			partnerID := asInt64(partner["id"])
			orders := h.searchIDsModel(t, side, "sale.order",
				[]interface{}{[]interface{}{"partner_id", "=", partnerID}})
			for _, order := range orders {
				h.deleteModelRPC(t, side, "sale.order", order)
			}
			moves := h.searchIDsModel(t, side, "account.move",
				[]interface{}{[]interface{}{"partner_id", "=", partnerID}})
			for _, move := range moves {
				h.resetAndDeleteSubtotalMove(t, side, move)
			}
			h.deleteModelRPC(t, side, "res.partner", partnerID)
		}
	}
}
