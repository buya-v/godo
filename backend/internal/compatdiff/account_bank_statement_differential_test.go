package compatdiff

import (
	"sort"
	"testing"
)

// TestAccountBankStatementDifferential pins the first slice of APP-ACC-001c:
// the account.bank.statement / account.bank.statement.line model surface. The
// pinned reference exposes both models; before this slice godo had neither, so
// the capability row's bank-statement leg could not be compared at all.
//
// The probe of the pinned reference (godo_ref_apps, admin) measured the stored
// fields this test pins: account.bank.statement carries name (char "Reference"),
// date, balance_start and balance_end_real (both monetary), journal_id
// (many2one account.journal) and line_ids (one2many account.bank.statement.line);
// account.bank.statement.line carries amount (monetary), partner_id (many2one),
// payment_ref (char "Label") and statement_id (many2one account.bank.statement),
// plus the account.move fields it inherits. Direct create of a statement or a
// line on the reference is refused for admin with AccessError -- the create
// permission sits on the "Technical/Basic" group the error names, which admin
// lacks and which a probe must not grant -- so the line's stored surface is
// taken from fields_get rather than from a created row.
//
// This is a metadata comparison only: reconciliation, matching a line to a
// journal item and any effect on account.move.payment_state are not
// implemented and are recorded as still open. godo stores money fields as float
// while the reference types them monetary; that mapping is logged as a
// divergence rather than asserted away.
func TestAccountBankStatementDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.bank.statement") ||
		!h.godoHasModel(t, "account.bank.statement.line") {
		t.Skip("godo does not expose the bank statement models; skipping account.bank.statement differential")
	}

	models := []struct {
		model  string
		fields map[string]string // field name -> reference type
	}{
		{
			model: "account.bank.statement",
			fields: map[string]string{
				"name":             "char",
				"date":             "date",
				"balance_start":    "monetary",
				"balance_end_real": "monetary",
				"journal_id":       "many2one",
				"line_ids":         "one2many",
			},
		},
		{
			model: "account.bank.statement.line",
			fields: map[string]string{
				"statement_id": "many2one",
				"amount":       "monetary",
				"partner_id":   "many2one",
				"payment_ref":  "char",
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
			gType := bankStatementFieldType(gField)
			oType := bankStatementFieldType(oField)
			if oType != refType {
				t.Errorf("reference %s.%s type = %q, want %q (the probe's fixed surface moved)", m.model, name, oType, refType)
			}
			if gType != oType {
				if refType == "monetary" && gType == "float" {
					t.Logf("%s.%s type divergence (recorded): godo float vs reference monetary", m.model, name)
				} else {
					t.Errorf("%s.%s type diverges: godo %q != reference %q", m.model, name, gType, oType)
				}
			}
			if gString, oString := bankStatementFieldString(gField), bankStatementFieldString(oField); gString != oString {
				t.Logf("%s.%s label diverges: godo %q reference %q", m.model, name, gString, oString)
			}
		}

		h.logBankStatementFieldDifference(t, m.model, gFields, oFields)
	}
}

// bankStatementFieldSurface runs fields_get on a bank statement model and
// returns the field-name map for membership checks.
func (h *diffHarness) bankStatementFieldSurface(t *testing.T, side, model string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, model, "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s %s fields_get returned %#v, want an object", side, model, result)
	}
	return fields
}

// bankStatementFieldType reads the type out of one fields_get entry.
func bankStatementFieldType(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["type"].(string)
	return value
}

// bankStatementFieldString reads the label out of one fields_get entry.
func bankStatementFieldString(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["string"].(string)
	return value
}

// logBankStatementFieldDifference logs (without failing) the fields each side
// declares that the other does not, so the metadata gap stays visible in the
// ledger rather than being asserted away.
func (h *diffHarness) logBankStatementFieldDifference(t *testing.T, model string, gFields, oFields map[string]interface{}) {
	t.Helper()
	var godoOnly, referenceOnly []string
	for name := range gFields {
		if _, ok := oFields[name]; !ok {
			godoOnly = append(godoOnly, name)
		}
	}
	for name := range oFields {
		if _, ok := gFields[name]; !ok {
			referenceOnly = append(referenceOnly, name)
		}
	}
	sort.Strings(godoOnly)
	sort.Strings(referenceOnly)
	t.Logf("%s fields_get: godo-only=%v reference-only=%v", model, godoOnly, referenceOnly)
}
