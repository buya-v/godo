package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestDifferentialRPCFalseClearsFields pins RPC-001's clear-a-field behavior.
// The reference answers write {"email": False} by emptying the column and reads
// it back as False; godo bound the bool straight to a varchar/date/bigint
// parameter and failed with "unable to encode false into text format for
// varchar". For a numeric field (integer/float/monetary) the reference instead
// converts False to 0 and reads it back as 0; godo failed to encode the bool
// into int4. crm.lead carries all six types in one record -- char (contact_name),
// date (date_deadline), many2one (partner_id), integer (color), float
// (probability) and monetary (expected_revenue) -- whereas res.partner has no
// writable date field.
func TestDifferentialRPCFalseClearsFields(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	const leadModel = "crm.lead"
	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-RPC001-Partner-%d", seedPrefix, stamp)
	leadName := fmt.Sprintf("%s-RPC001-Lead-%d", seedPrefix, stamp)

	// Numeric seed values let the test prove the values round-tripped before the
	// clear, so a read-back of 0 proves the coercion rather than an empty column.
	numericSeed := map[string]interface{}{"color": 7, "probability": 42.5, "expected_revenue": 123.45}

	godoPartner := h.createModelRPC(t, "godo", partnerModel, map[string]interface{}{
		"name": partnerName, "is_company": true,
	})
	odooPartner := h.createModelRPC(t, "reference", partnerModel, map[string]interface{}{
		"name": partnerName, "is_company": true,
	})
	h.godoIDs = append(h.godoIDs, godoPartner)
	h.odooIDs = append(h.odooIDs, odooPartner)

	godoLeadValues := map[string]interface{}{
		"name": leadName, "type": "lead", "contact_name": "Clear Me", "date_deadline": "2026-05-04", "partner_id": godoPartner,
	}
	odooLeadValues := map[string]interface{}{
		"name": leadName, "type": "lead", "contact_name": "Clear Me", "date_deadline": "2026-05-04", "partner_id": odooPartner,
	}
	for field, value := range numericSeed {
		godoLeadValues[field] = value
		odooLeadValues[field] = value
	}

	// The lead cleanup is registered before the reference lead is created so a
	// failed reference create still removes the godo lead that references the
	// partner before the harness cleanup deletes the partner (FK order).
	var odooLead int64
	godoLead := h.createModelRPC(t, "godo", leadModel, godoLeadValues)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		h.ctx = ctx
		h.deleteModelRPC(t, "godo", leadModel, godoLead)
		if odooLead != 0 {
			h.deleteModelRPC(t, "reference", leadModel, odooLead)
		}
	})
	odooLead = h.createModelRPC(t, "reference", leadModel, odooLeadValues)

	fields := []interface{}{"contact_name", "date_deadline", "partner_id", "color", "probability", "expected_revenue"}
	clearValues := map[string]interface{}{
		"contact_name": false, "date_deadline": false, "partner_id": false,
		"color": false, "probability": false, "expected_revenue": false,
	}

	// The values must round-trip before the clear, otherwise a passing clear
	// would prove nothing.
	before := map[string]map[string]interface{}{
		"godo":      h.readModelRPC(t, "godo", leadModel, godoLead, fields),
		"reference": h.readModelRPC(t, "reference", leadModel, odooLead, fields),
	}
	if got := before["reference"]["contact_name"]; got != "Clear Me" {
		t.Fatalf("reference contact_name before clear = %#v, want %q", got, "Clear Me")
	}
	if got := before["reference"]["date_deadline"]; got != "2026-05-04" {
		t.Fatalf("reference date_deadline before clear = %#v, want %q", got, "2026-05-04")
	}
	if got := before["reference"]["partner_id"]; got != odooPartner {
		// The reference reads many2one as [id, display_name]; the differential
		// RPC wire suite already pins that shape, so only the id matters here.
		pair, ok := got.([]interface{})
		if !ok || len(pair) != 2 || asInt64(pair[0]) != odooPartner {
			t.Fatalf("reference partner_id before clear = %#v, want id %d", got, odooPartner)
		}
	}
	for _, side := range []string{"godo", "reference"} {
		for field, want := range numericSeed {
			got, ok := asFloat64(before[side][field])
			wantFloat, _ := asFloat64(want)
			if !ok || got != wantFloat {
				t.Fatalf("%s %s before clear = %#v, want %v", side, field, before[side][field], want)
			}
		}
	}

	// Clear the char, the date, the many2one and the three numeric fields with
	// False on both systems.
	h.writeModelRPC(t, "godo", leadModel, godoLead, clearValues)
	h.writeModelRPC(t, "reference", leadModel, odooLead, clearValues)

	after := map[string]map[string]interface{}{
		"godo":      h.readModelRPC(t, "godo", leadModel, godoLead, fields),
		"reference": h.readModelRPC(t, "reference", leadModel, odooLead, fields),
	}
	for _, field := range []string{"contact_name", "date_deadline", "partner_id"} {
		if got := after["reference"][field]; got != false {
			t.Errorf("reference %s after False clear = %#v, want false", field, got)
		}
		if got := after["godo"][field]; got != false {
			t.Errorf("godo %s after False clear = %#v, want false", field, got)
		}
	}
	// Odoo coerces False to 0 on integer/float/monetary and reads it back as 0,
	// unlike the cleared-to-False non-numeric types above.
	for _, field := range []string{"color", "probability", "expected_revenue"} {
		for _, side := range []string{"godo", "reference"} {
			got, ok := asFloat64(after[side][field])
			if !ok || got != 0 {
				t.Errorf("%s %s after False clear = %#v, want 0", side, field, after[side][field])
			}
		}
	}

	// Compare the whole cleared read, not just the six fields, so a changed
	// companion field would surface as a divergence. The surrogate id is a
	// per-system counter, so it cannot be equal across the two databases.
	delete(after["godo"], "id")
	delete(after["reference"], "id")
	h.compareRecordResult(t, "RPC-001 false clears char/date/many2one and coerces numerics to 0", after["godo"], after["reference"])
}

// asFloat64 converts a JSON-RPC numeric value to float64. JSON numbers decode
// to float64, but a Go-native integer may reach this helper through a harness
// path, so ints are accepted too.
func asFloat64(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int64:
		return float64(v), true
	case int:
		return float64(v), true
	}
	return 0, false
}

// setupAppsRecordAPIHarness is setupRecordAPIHarness for tests that need a
// model from the apps reference database (godo_ref_apps, which has crm and
// sale_crm); the godo side is the same isolated instance. The pinned-reference
// and godo reachability checks match the other differential suites so the same
// environment skips apply.
func setupAppsRecordAPIHarness(t *testing.T) *diffHarness {
	t.Helper()
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	t.Logf("godo backend reachable at %s (admin login ok)", godoURL)
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}
	t.Cleanup(h.cleanup)

	// Remove leftovers from an interrupted earlier run: leads before the
	// partners they may reference.
	h.deleteSeededModel(t, "crm.lead")
	h.deleteSeeded(t)
	return h
}

// deleteSeededModel removes model records named with the seed prefix on both
// sides, so an interrupted earlier run cannot leave a referencing row behind.
func (h *diffHarness) deleteSeededModel(t *testing.T, model string) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix}}
	for _, side := range []string{"godo", "reference"} {
		if ids := h.searchIDsModel(t, side, model, domain); len(ids) > 0 {
			t.Logf("%s: removing %d leftover seeded %s record(s)", side, len(ids), model)
			for _, id := range ids {
				h.deleteModelRPC(t, side, model, id)
			}
		}
	}
}

// searchIDsModel runs a search_read of only ids and returns them.
func (h *diffHarness) searchIDsModel(t *testing.T, side, model string, domain []interface{}) []int64 {
	t.Helper()
	records := asRecordList(t, side+" search_read", h.callModelRPC(t, side, model, "search_read", []interface{}{domain, []interface{}{"id"}}))
	ids := make([]int64, 0, len(records))
	for _, record := range records {
		ids = append(ids, asInt64(record["id"]))
	}
	return ids
}

// createModelRPC creates one record of model on the chosen side and returns its
// id. It is the model-parameterized counterpart of createPartnerRPC.
func (h *diffHarness) createModelRPC(t *testing.T, side, model string, values map[string]interface{}) int64 {
	t.Helper()
	id := asInt64(h.callModelRPC(t, side, model, "create", []interface{}{values}))
	if id == 0 {
		t.Fatalf("%s create of %s returned no id", side, model)
	}
	return id
}

// writeModelRPC writes values to one record of model on the chosen side.
func (h *diffHarness) writeModelRPC(t *testing.T, side, model string, id int64, values map[string]interface{}) {
	t.Helper()
	h.callModelRPC(t, side, model, "write", []interface{}{[]interface{}{id}, values})
}

// readModelRPC reads fields of one record of model and returns the record.
func (h *diffHarness) readModelRPC(t *testing.T, side, model string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	records := asRecordList(t, side+" read", h.callModelRPC(t, side, model, "read", []interface{}{[]interface{}{id}, fields}))
	if len(records) != 1 {
		t.Fatalf("%s read of %s id %d returned %d records, want 1", side, model, id, len(records))
	}
	return records[0]
}

// deleteModelRPC removes one record of model on the chosen side, best effort.
func (h *diffHarness) deleteModelRPC(t *testing.T, side, model string, id int64) {
	t.Helper()
	if side == "godo" {
		if _, err := h.godoRPC(t, model, "unlink", []interface{}{[]interface{}{id}}, nil); err != nil {
			h.logf("godo delete %s id %d failed: %v", model, id, err)
		}
		return
	}
	if model == partnerModel {
		// Delegate partners to the shared helper so the rows that block the
		// unlink are cleared in order and a failure is reported.
		h.odooDeletePartner(t, id)
		return
	}
	if err := h.odoo.ExecuteKW(h.ctx, model, "unlink", []interface{}{[]interface{}{id}}, nil, nil); err != nil {
		h.logf("reference unlink %s id %d failed: %v", model, id, err)
	}
}

// callModelRPC runs one execute_kw call on the chosen side for an arbitrary
// model and fails on a transport or RPC error.
func (h *diffHarness) callModelRPC(t *testing.T, side, model, method string, args []interface{}) interface{} {
	t.Helper()
	if side == "godo" {
		result, err := h.godoRPC(t, model, method, args, nil)
		if err != nil {
			t.Fatalf("godo %s.%s failed: %v", model, method, err)
		}
		return result
	}
	var result interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, method, args, nil, &result); err != nil {
		t.Fatalf("reference %s.%s failed: %v", model, method, err)
	}
	return result
}
