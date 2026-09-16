package compatdiff

import (
	"sort"
	"testing"
)

// TestAccountPaymentMethodDifferential pins APP-ACC-001e: the
// account.payment.method dictionary. The pinned reference (godo_ref_apps,
// admin) ships exactly two rows, the inbound and outbound manual methods, and
// holds them under its own xmlids account.account_payment_method_manual_in /
// account.account_payment_method_manual_out. Before this slice godo had no
// account.payment.method model or table, so a registered payment could not
// resolve a method and the dictionary could not be compared at all.
//
// The probe measured the shipped rows: name "Manual Payment", code "manual",
// payment_type inbound|outbound. It also measured the fields this test pins:
// name (char, "Name", required), code (char, "Code", required) and
// payment_type (selection, "Payment Type", required,
// inbound "Inbound" / outbound "Outbound"), plus the id column.
//
// The round-trip is: resolve each reference xmlid through ir.model.data, then
// read the seeded row it names on each side and compare name, code and
// payment_type. godo has no account.payment.method.line model and
// account.payment has no payment_method_line_id, so the reference's
// account.payment -> method.line -> method link is not modelled; the payment
// registration flow is unchanged and that link is recorded as still open.
func TestAccountPaymentMethodDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.payment.method") {
		t.Skip("godo does not expose account.payment.method; skipping the payment method differential")
	}

	// Field surface pinned from the reference probe.
	model := "account.payment.method"
	refFields := map[string]string{
		"name":         "char",
		"code":         "char",
		"payment_type": "selection",
	}
	refLabels := map[string]string{
		"name":         "Name",
		"code":         "Code",
		"payment_type": "Payment Type",
	}
	gFields := h.paymentMethodFieldSurface(t, "godo", model)
	oFields := h.paymentMethodFieldSurface(t, "reference", model)
	for name, refType := range refFields {
		gField, gOK := gFields[name]
		oField, oOK := oFields[name]
		if !gOK {
			t.Errorf("godo %s does not declare %s", model, name)
			continue
		}
		if !oOK {
			t.Errorf("reference %s does not declare %s", model, name)
			continue
		}
		if gType, oType := paymentMethodFieldType(gField), paymentMethodFieldType(oField); oType != refType {
			t.Errorf("reference %s.%s type = %q, want %q (the probe's fixed surface moved)", model, name, oType, refType)
		} else if gType != oType {
			t.Errorf("%s.%s type diverges: godo %q != reference %q", model, name, gType, oType)
		}
		if gString, oString := paymentMethodFieldString(gField), paymentMethodFieldString(oField); oString != refLabels[name] {
			t.Errorf("reference %s.%s label = %q, want %q", model, name, oString, refLabels[name])
		} else if gString != oString {
			t.Errorf("%s.%s label diverges: godo %q reference %q", model, name, gString, oString)
		}
	}
	h.logPaymentMethodFieldDifference(t, model, gFields, oFields)

	// The two shipped methods, resolved through the reference's xmlids.
	want := map[string]map[string]string{
		"account_payment_method_manual_in":  {"name": "Manual Payment", "code": "manual", "payment_type": "inbound"},
		"account_payment_method_manual_out": {"name": "Manual Payment", "code": "manual", "payment_type": "outbound"},
	}
	names := make([]string, 0, len(want))
	for name := range want {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, xmlid := range names {
		gResID, gErr := h.paymentMethodXMLIDResID(t, "godo", xmlid)
		oResID, oErr := h.paymentMethodXMLIDResID(t, "reference", xmlid)
		if gErr {
			t.Errorf("godo has no xmlid account.%s resolving to a payment method", xmlid)
			continue
		}
		if oErr {
			t.Errorf("reference has no xmlid account.%s resolving to a payment method", xmlid)
			continue
		}
		if gResID == 0 || oResID == 0 {
			t.Errorf("xmlid account.%s resolved to a zero res_id (godo %d, reference %d)", xmlid, gResID, oResID)
			continue
		}

		gRow := h.paymentMethodRow(t, "godo", gResID)
		oRow := h.paymentMethodRow(t, "reference", oResID)
		for field, expected := range want[xmlid] {
			if got := paymentMethodString(gRow[field]); got != expected {
				t.Errorf("godo method account.%s.%s = %q, want %q", xmlid, field, got, expected)
			}
			if got := paymentMethodString(oRow[field]); got != expected {
				t.Errorf("reference method account.%s.%s = %q, want %q (the reference's shipped method moved)", xmlid, field, got, expected)
			}
			if gString, oString := paymentMethodString(gRow[field]), paymentMethodString(oRow[field]); gString != oString {
				t.Errorf("method account.%s.%s diverges: godo %q != reference %q", xmlid, field, gString, oString)
			}
		}
	}
}

// paymentMethodFieldSurface runs fields_get on account.payment.method and
// returns the field-name map for membership checks.
func (h *diffHarness) paymentMethodFieldSurface(t *testing.T, side, model string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, model, "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s %s fields_get returned %#v, want an object", side, model, result)
	}
	return fields
}

// paymentMethodFieldType reads the type out of one fields_get entry.
func paymentMethodFieldType(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["type"].(string)
	return value
}

// paymentMethodFieldString reads the label out of one fields_get entry.
func paymentMethodFieldString(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["string"].(string)
	return value
}

// paymentMethodXMLIDResID resolves account.<xmlid> to the account.payment.method
// id it names, on either side. The bool reports a missing xmlid.
func (h *diffHarness) paymentMethodXMLIDResID(t *testing.T, side, xmlid string) (int64, bool) {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"module", "=", "account"},
		[]interface{}{"name", "=", xmlid},
		[]interface{}{"model", "=", "account.payment.method"},
	}
	records := asRecordList(t, side+" search_read ir.model.data", h.callModelRPC(t, side, "ir.model.data", "search_read",
		[]interface{}{domain, []interface{}{"res_id"}}))
	if len(records) == 0 {
		return 0, true
	}
	return asInt64(records[0]["res_id"]), false
}

// paymentMethodRow reads the seeded method's name, code and payment_type.
func (h *diffHarness) paymentMethodRow(t *testing.T, side string, id int64) map[string]interface{} {
	t.Helper()
	return asRecordList(t, side+" read account.payment.method", h.callModelRPC(t, side, "account.payment.method", "read",
		[]interface{}{[]interface{}{id}, []interface{}{"name", "code", "payment_type"}}))[0]
}

// paymentMethodString reads a scalar field from a read() row.
func paymentMethodString(value interface{}) string {
	s, _ := value.(string)
	return s
}

// logPaymentMethodFieldDifference logs (without failing) the fields each side
// declares that the other does not, so the metadata gap stays visible.
func (h *diffHarness) logPaymentMethodFieldDifference(t *testing.T, model string, gFields, oFields map[string]interface{}) {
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
