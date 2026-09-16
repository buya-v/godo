package compatdiff

import (
	"sort"
	"testing"
)

// TestAccountIncotermsDifferential pins the first slice of APP-ACC-001f: the
// account.incoterms model surface. The pinned reference exposes the model and
// holds 11 seeded incoterms; before this slice godo registered neither, so the
// capability row's incoterms leg could not be compared at all.
//
// The probe of the pinned reference (godo_ref_apps, admin) measured the stored
// fields this test pins: name (char "Name", required, translated), code (char
// "Code", required, size 3) and active (boolean "Active"). The same probe
// measured the 11 rows compared below.
//
// This is a metadata and seed comparison only. The reference also exposes
// account.move.invoice_incoterm_id, account.move.incoterm_location,
// sale.order.incoterm and sale.order.incoterm_location; none of those is
// wired in godo by this slice, and wiring incoterms into invoicing or delivery
// is recorded as still open.
func TestAccountIncotermsDifferential(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	if !h.godoHasModel(t, "account.incoterms") {
		t.Skip("godo does not expose account.incoterms; skipping account.incoterms differential")
	}

	// The stored surface the reference exposes, from its fields_get.
	fields := map[string]string{
		"name":   "char",
		"code":   "char",
		"active": "boolean",
	}
	gFields := h.incotermFieldSurface(t, "godo")
	oFields := h.incotermFieldSurface(t, "reference")
	for name, refType := range fields {
		gField, gOK := gFields[name]
		oField, oOK := oFields[name]
		if !gOK {
			t.Errorf("godo account.incoterms does not declare %s", name)
			continue
		}
		if !oOK {
			t.Errorf("reference account.incoterms does not declare %s", name)
			continue
		}
		gType, oType := bankStatementFieldType(gField), bankStatementFieldType(oField)
		if oType != refType {
			t.Errorf("reference account.incoterms.%s type = %q, want %q (the probe's fixed surface moved)", name, oType, refType)
		}
		if gType != oType {
			t.Errorf("account.incoterms.%s type diverges: godo %q != reference %q", name, gType, oType)
		}
		if gString, oString := bankStatementFieldString(gField), bankStatementFieldString(oField); gString != oString {
			t.Errorf("account.incoterms.%s label diverges: godo %q != reference %q", name, gString, oString)
		}
	}

	// The reference holds exactly 11 incoterms; godo's migration 000018 seeds
	// the same rows. Compare them resolved by code, the reference's own xmlid
	// suffix.
	want := map[string]string{
		"EXW": "EX WORKS",
		"FCA": "FREE CARRIER",
		"FAS": "FREE ALONGSIDE SHIP",
		"FOB": "FREE ON BOARD",
		"CFR": "COST AND FREIGHT",
		"CIF": "COST, INSURANCE AND FREIGHT",
		"CPT": "CARRIAGE PAID TO",
		"CIP": "CARRIAGE AND INSURANCE PAID TO",
		"DPU": "DELIVERED AT PLACE UNLOADED",
		"DAP": "DELIVERED AT PLACE",
		"DDP": "DELIVERED DUTY PAID",
	}
	godoRows := h.incotermRowsByCode(t, "godo")
	oRows := h.incotermRowsByCode(t, "reference")

	if len(oRows) != len(want) {
		t.Errorf("reference account.incoterms rows = %d, want %d", len(oRows), len(want))
	}
	if len(godoRows) != len(want) {
		t.Errorf("godo account.incoterms rows = %d, want %d", len(godoRows), len(want))
	}

	codes := make([]string, 0, len(want))
	for code := range want {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		refName, refOK := oRows[code]
		godoName, godoOK := godoRows[code]
		if !refOK {
			t.Errorf("reference account.incoterms missing code %s", code)
			continue
		}
		if !godoOK {
			t.Errorf("godo account.incoterms missing code %s", code)
			continue
		}
		if want[code] != refName {
			t.Errorf("reference account.incoterms %s name = %q, want %q (the probe's fixed data moved)", code, refName, want[code])
		}
		if godoName != refName {
			t.Errorf("account.incoterms %s name diverges: godo %q != reference %q", code, godoName, refName)
		}
	}
}

// incotermFieldSurface runs fields_get on account.incoterms and returns the
// field-name map for membership checks.
func (h *diffHarness) incotermFieldSurface(t *testing.T, side string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, "account.incoterms", "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s account.incoterms fields_get returned %#v, want an object", side, result)
	}
	return fields
}

// incotermRowsByCode reads every account.incoterms row and indexes its name by
// code, so the two sides compare independently of their numeric ids.
func (h *diffHarness) incotermRowsByCode(t *testing.T, side string) map[string]string {
	t.Helper()
	records := asRecordList(t, side+" account.incoterms search_read",
		h.callModelRPC(t, side, "account.incoterms", "search_read",
			[]interface{}{[]interface{}{}, []interface{}{"id", "code", "name"}}))
	out := make(map[string]string, len(records))
	for _, record := range records {
		code, _ := record["code"].(string)
		name, _ := record["name"].(string)
		if code == "" {
			t.Errorf("%s account.incoterms row %v has no code", side, record["id"])
			continue
		}
		if _, dup := out[code]; dup {
			t.Errorf("%s account.incoterms has duplicate code %s", side, code)
		}
		out[code] = name
	}
	return out
}
