package compatdiff

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestAccountPaymentTermDifferential pins the first slice of APP-ACC-001d: the
// account.payment.term / account.payment.term.line model surface. Before this
// slice godo had no account_payment_term table at all, so APP-ACC-001's
// due-date leg could not be compared. The pinned reference (godo_ref_apps,
// admin) ships ten payment terms; the immediate one ("Immediate Payment", one
// line) and the multi-line one ("30% Now, Balance 60 Days", two lines) were
// read to measure the shape.
//
// The test has two parts. First a fields_get comparison of both models against
// the reference, including the selection values and labels of the line's value
// and delay_type fields. Second a read comparison of one ZQ7 term with two
// lines created on both sides: the term's name, note and company_id, the two
// lines' value / value_amount / delay_type / nb_days / days_next_month and the
// payment_id back-reference are compared. The reference reads a one2many as
// bare ids while godo's reader inlines the related records, so the container
// shape is normalised to ids and the difference is logged as a recorded
// divergence rather than asserted away.
//
// Wiring a payment term into an invoice's due-date computation is deliberately
// NOT implemented here and is recorded as still open.
func TestAccountPaymentTermDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.payment.term") ||
		!h.godoHasModel(t, "account.payment.term.line") {
		t.Skip("godo does not expose the payment term models; skipping account.payment.term differential")
	}
	h.deleteSeededPaymentTerms(t)
	t.Cleanup(func() { h.deleteSeededPaymentTerms(t) })

	models := []struct {
		model  string
		fields map[string]string // field name -> reference type
	}{
		{
			model: "account.payment.term",
			fields: map[string]string{
				"name":       "char",
				"note":       "html",
				"company_id": "many2one",
				"line_ids":   "one2many",
			},
		},
		{
			model: "account.payment.term.line",
			fields: map[string]string{
				"payment_id":      "many2one",
				"value":           "selection",
				"value_amount":    "float",
				"delay_type":      "selection",
				"nb_days":         "integer",
				"days_next_month": "char",
			},
		},
	}

	for _, m := range models {
		gFields := h.bankStatementFieldSurface(t, "godo", m.model)
		oFields := h.bankStatementFieldSurface(t, "reference", m.model)

		for name, refType := range m.fields {
			gField, gOK := gFields[name]
			oField, oOK := oFields[name]
			if !gOK {
				t.Errorf("godo %s does not declare %s", m.model, name)
				continue
			}
			if !oOK {
				t.Errorf("reference %s does not declare %s", m.model, name)
				continue
			}
			gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField)
			if oType != refType {
				t.Errorf("reference %s.%s type = %q, want %q (the probe's fixed surface moved)", m.model, name, oType, refType)
			}
			if gType != oType {
				t.Errorf("%s.%s type diverges: godo %q != reference %q", m.model, name, gType, oType)
			}
			// company_id carries the owner-approved ORM-001e display rename, so
			// its label is the one intentionally recorded pair rather than an
			// equality leg: godo says "Organisation", the reference keeps
			// "Company". Both sides are pinned exactly, which is stricter than
			// the former equality leg rather than a loosening of it.
			if m.model == "account.payment.term" && name == "company_id" {
				if gString, oString := bankStatementFieldString(gField), bankStatementFieldString(oField); gString != "Organisation" || oString != "Company" {
					t.Errorf("%s.%s label pair moved: godo %q reference %q, want godo \"Organisation\" reference \"Company\"", m.model, name, gString, oString)
				}
			} else if gString, oString := bankStatementFieldString(gField), bankStatementFieldString(oField); gString != oString {
				t.Errorf("%s.%s label diverges: godo %q reference %q", m.model, name, gString, oString)
			}
			// A selection's values are part of the surface: the reference's
			// percent/fixed and delay shapes must be declared, not approximated.
			if gSel, oSel := paymentTermFieldSelection(gField), paymentTermFieldSelection(oField); len(oSel) > 0 || len(gSel) > 0 {
				if strings.Join(gSel, ",") != strings.Join(oSel, ",") {
					t.Errorf("%s.%s selection diverges: godo %v reference %v", m.model, name, gSel, oSel)
				}
			}
		}

		h.logBankStatementFieldDifference(t, m.model, gFields, oFields)
	}

	// Read comparison: one ZQ7 term with two lines on both systems.
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	termName := seedPrefix + "AccountTerm-" + suffix
	note := "<p>ZQ7 payment term note</p>"
	termValues := map[string]interface{}{
		"name": termName,
		"note": note,
		"line_ids": []interface{}{
			[]interface{}{0, 0, map[string]interface{}{
				"value": "percent", "value_amount": 30.0,
				"delay_type": "days_after", "nb_days": 0, "days_next_month": "10",
			}},
			[]interface{}{0, 0, map[string]interface{}{
				"value": "percent", "value_amount": 70.0,
				"delay_type": "days_after", "nb_days": 60, "days_next_month": "10",
			}},
		},
	}
	gTermID := h.createModelRPC(t, "godo", "account.payment.term", termValues)
	oTermID := h.createModelRPC(t, "reference", "account.payment.term", termValues)
	t.Cleanup(func() {
		h.deleteModelRPC(t, "godo", "account.payment.term", gTermID)
		h.deleteModelRPC(t, "reference", "account.payment.term", oTermID)
	})

	readFields := []interface{}{"name", "note", "company_id", "line_ids"}
	gTerm := h.readModelRPC(t, "godo", "account.payment.term", gTermID, readFields)
	oTerm := h.readModelRPC(t, "reference", "account.payment.term", oTermID, readFields)

	if gTerm["name"] != termName || oTerm["name"] != termName {
		t.Errorf("term name = godo %v / reference %v, want %q", gTerm["name"], oTerm["name"], termName)
	}
	if gTerm["note"] != note || oTerm["note"] != note {
		t.Errorf("term note = godo %v / reference %v, want %q", gTerm["note"], oTerm["note"], note)
	}
	if truthy(gTerm["company_id"]) || truthy(oTerm["company_id"]) {
		t.Errorf("term company_id = godo %v / reference %v, want unset on both", gTerm["company_id"], oTerm["company_id"])
	}

	gLineIDs := paymentTermLineIDs(t, "godo", gTerm["line_ids"])
	oLineIDs := paymentTermLineIDs(t, "reference", oTerm["line_ids"])
	if len(gLineIDs) != 2 || len(oLineIDs) != 2 {
		t.Fatalf("term line_ids = godo %v / reference %v, want two lines on both", gLineIDs, oLineIDs)
	}
	if _, godoInlined := gTerm["line_ids"].([]interface{})[0].(map[string]interface{}); godoInlined {
		t.Logf("account.payment.term.line_ids shape divergence (recorded): reference reads bare ids %v, godo inlines related records", oTerm["line_ids"])
	}

	lineFields := []interface{}{"payment_id", "value", "value_amount", "delay_type", "nb_days", "days_next_month"}
	gLines := h.readPaymentTermLines(t, "godo", gTermID, gLineIDs, lineFields)
	oLines := h.readPaymentTermLines(t, "reference", oTermID, oLineIDs, lineFields)

	for _, amount := range []float64{30, 70} {
		gLine, gOK := gLines[amount]
		oLine, oOK := oLines[amount]
		if !gOK || !oOK {
			t.Errorf("line with value_amount %v missing: godo=%v reference=%v", amount, gOK, oOK)
			continue
		}
		for _, field := range []string{"value", "delay_type", "nb_days", "days_next_month"} {
			if fmt.Sprint(gLine[field]) != fmt.Sprint(oLine[field]) {
				t.Errorf("line %v.%s = godo %v reference %v", amount, field, gLine[field], oLine[field])
			}
		}
		if gRef := paymentTermReferenceID(gLine["payment_id"]); gRef != gTermID {
			t.Errorf("line %v payment_id = %v, want the term id %d", amount, gLine["payment_id"], gTermID)
		}
		if oRef := paymentTermReferenceID(oLine["payment_id"]); oRef != oTermID {
			t.Errorf("line %v payment_id = %v, want the term id %d", amount, oLine["payment_id"], oTermID)
		}
		if gRef, oRef := paymentTermReferenceLabel(gLine["payment_id"]), paymentTermReferenceLabel(oLine["payment_id"]); gRef != oRef {
			t.Errorf("line %v payment_id label = godo %q reference %q", amount, gRef, oRef)
		}
	}
}

// paymentTermFieldSelection reads the selection keys out of one fields_get
// entry, preserving declaration order so a reordered selection is visible.
func paymentTermFieldSelection(field interface{}) []string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return nil
	}
	raw, ok := entry["selection"].([]interface{})
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(raw))
	for _, item := range raw {
		pair, ok := item.([]interface{})
		if !ok || len(pair) == 0 {
			continue
		}
		if key, ok := pair[0].(string); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

// paymentTermLineIDs normalises a read one2many to its ids: the reference
// returns bare ids, godo inlines the related records.
func paymentTermLineIDs(t *testing.T, side string, raw interface{}) []int64 {
	t.Helper()
	list, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("%s (one2many) = %#v, want a list", side, raw)
	}
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		if record, isRecord := item.(map[string]interface{}); isRecord {
			ids = append(ids, asInt64(record["id"]))
			continue
		}
		ids = append(ids, asInt64(item))
	}
	return ids
}

// readPaymentTermLines reads each line and indexes it by its value_amount, the
// share of the total each line carries, so the two-sided comparison does not
// depend on the ids each side allocated.
func (h *diffHarness) readPaymentTermLines(t *testing.T, side string, termID int64, ids []int64, fields []interface{}) map[float64]map[string]interface{} {
	t.Helper()
	out := make(map[float64]map[string]interface{}, len(ids))
	for _, id := range ids {
		line := h.readModelRPC(t, side, "account.payment.term.line", id, fields)
		amount, ok := asFloat64(line["value_amount"])
		if !ok {
			t.Fatalf("%s line %d value_amount = %#v, want a number", side, id, line["value_amount"])
		}
		if ref := paymentTermReferenceID(line["payment_id"]); ref != termID {
			t.Fatalf("%s line %d payment_id = %#v, want term %d", side, id, line["payment_id"], termID)
		}
		out[amount] = line
	}
	return out
}

// paymentTermReferenceID reads the id out of a many2one value, which both
// systems render as [id, display_name].
func paymentTermReferenceID(raw interface{}) int64 {
	pair, ok := raw.([]interface{})
	if !ok || len(pair) == 0 {
		return 0
	}
	return asInt64(pair[0])
}

// paymentTermReferenceLabel reads the display name out of a many2one value.
func paymentTermReferenceLabel(raw interface{}) string {
	pair, ok := raw.([]interface{})
	if !ok || len(pair) < 2 {
		return ""
	}
	label, _ := pair[1].(string)
	return label
}

// deleteSeededPaymentTerms removes ZQ7-seeded payment terms (and, by cascade,
// their lines) from both sides, so an interrupted run cannot leave a term
// behind on the shared reference.
func (h *diffHarness) deleteSeededPaymentTerms(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix}}
	for _, side := range []string{"godo", "reference"} {
		if side == "godo" {
			if !h.godoHasModel(t, "account.payment.term") {
				continue
			}
		} else if !h.odooModelInstalled("account.payment.term") {
			continue
		}
		ids := h.searchIDsModel(t, side, "account.payment.term", domain)
		if len(ids) == 0 {
			continue
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		t.Logf("%s: removing %d leftover seeded account.payment.term record(s)", side, len(ids))
		for _, id := range ids {
			h.deleteModelRPC(t, side, "account.payment.term", id)
		}
	}
}

// truthy reports whether a read value is set: false, nil and 0 read as unset.
func truthy(raw interface{}) bool {
	switch value := raw.(type) {
	case nil:
		return false
	case bool:
		return value
	case float64:
		return value != 0
	case int64:
		return value != 0
	case int:
		return value != 0
	case string:
		return value != ""
	case []interface{}:
		return len(value) > 0
	}
	return true
}
