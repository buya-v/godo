package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestResPartnerStateDifferential pins REF-001e: res.country.state is seeded
// with the reference's 1780 states and res.partner.state_id is a stored
// many2one to it.
//
// Measured read-only on the pinned reference (godo_ref_apps):
//   - res.country.state stores name (char, "State Name"), code (char, "State
//     Code") and country_id (many2one res.country, "Country"); the pair
//     (country code, state code) is unique across all 1780 rows, so a state is
//     resolved by that pair rather than by an id, which does not agree across
//     systems.
//   - res.partner.state_id is type many2one, relation res.country.state,
//     string "State", store=true, required=false, and a partner that has one
//     reads the value back as an [id, name] pair.
//   - the reference list arch hides state_id by default and the form shows it;
//     the reference search and kanban arches do not name it. Those arch pins
//     are covered by VIEW-001/VIEW-003, not here.
//
// Every record carries a ZQ7 prefix and is removed from both systems at the
// end.
func TestResPartnerStateDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping res.partner state differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// --- res.country.state's three stored fields must match. ---
	gStateFields := h.bankStatementFieldSurface(t, "godo", "res.country.state")
	oStateFields := h.bankStatementFieldSurface(t, "reference", "res.country.state")
	for _, name := range []string{"name", "code", "country_id"} {
		gField, gOK := gStateFields[name]
		oField, oOK := oStateFields[name]
		if !gOK || !oOK {
			t.Fatalf("res.country.state.%s fields_get: godo present=%v, reference present=%v, want present on both", name, gOK, oOK)
		}
		if got, want := bankStatementFieldType(gField), bankStatementFieldType(oField); got != want {
			t.Errorf("res.country.state.%s type diverges: godo %q, reference %q", name, got, want)
		}
		if got, want := bankStatementFieldString(gField), bankStatementFieldString(oField); got != want {
			t.Errorf("res.country.state.%s label diverges: godo %q, reference %q", name, got, want)
		}
	}
	if got := incotermWiringFieldRelation(oStateFields["country_id"]); got != "res.country" {
		t.Errorf("reference res.country.state.country_id relation = %q, want res.country", got)
	}
	if got := incotermWiringFieldRelation(gStateFields["country_id"]); got != "res.country" {
		t.Errorf("godo res.country.state.country_id relation = %q, want res.country", got)
	}

	// --- fields_get: res.partner.state_id type, relation, label and store. ---
	gFields := h.bankStatementFieldSurface(t, "godo", "res.partner")
	oFields := h.bankStatementFieldSurface(t, "reference", "res.partner")
	gField, gOK := gFields["state_id"]
	oField, oOK := oFields["state_id"]
	if !gOK || !oOK {
		t.Fatalf("res.partner.state_id fields_get: godo present=%v, reference present=%v, want present on both", gOK, oOK)
	}
	for side, field := range map[string]interface{}{"godo": gField, "reference": oField} {
		if got := bankStatementFieldType(field); got != "many2one" {
			t.Errorf("%s res.partner.state_id type = %q, want many2one", side, got)
		}
		if got := incotermWiringFieldRelation(field); got != "res.country.state" {
			t.Errorf("%s res.partner.state_id relation = %q, want res.country.state", side, got)
		}
		if got := bankStatementFieldString(field); got != "State" {
			t.Errorf("%s res.partner.state_id label = %q, want %q", side, got, "State")
		}
		if got := incotermWiringFieldStore(field); !got {
			t.Errorf("%s res.partner.state_id is not stored", side)
		}
	}

	// --- total state count must be the reference's 1780 on both sides. ---
	gCount := cfSearchCount(t, h, "godo", "res.country.state", []interface{}{})
	oCount := cfSearchCount(t, h, "reference", "res.country.state", []interface{}{})
	t.Logf("res.country.state rows: godo %.0f, reference %.0f", gCount, oCount)
	if gCount != oCount {
		t.Errorf("res.country.state count diverges: godo %.0f, reference %.0f", gCount, oCount)
	}
	if oCount != 1780 {
		t.Errorf("reference res.country.state count = %.0f, want the pinned 1780 (reference changed?)", oCount)
	}
	if gCount != 1780 {
		t.Errorf("godo res.country.state count = %.0f, want 1780 (core migration 000064 did not fully seed?)", gCount)
	}

	// --- resolve states by (country code, state code) on each side. ---
	countryByCode := func(side, code string) int64 {
		t.Helper()
		rows := cfSearchRead(t, h, side, "res.country",
			[]interface{}{[]interface{}{"code", "=", code}}, []string{"id", "name", "code"})
		if len(rows) != 1 {
			t.Fatalf("[%s] res.country code=%q returned %d rows, want exactly 1", side, code, len(rows))
		}
		return asInt64(rows[0]["id"])
	}
	stateByPair := func(side, countryCode, stateCode string) (int64, string) {
		t.Helper()
		countryID := countryByCode(side, countryCode)
		rows := cfSearchRead(t, h, side, "res.country.state",
			[]interface{}{
				[]interface{}{"country_id", "=", countryID},
				[]interface{}{"code", "=", stateCode},
			}, []string{"id", "name", "code"})
		if len(rows) != 1 {
			t.Fatalf("[%s] res.country.state country=%s code=%q returned %d rows, want exactly 1",
				side, countryCode, stateCode, len(rows))
		}
		return asInt64(rows[0]["id"]), cfString(rows[0]["name"])
	}

	pairs := []struct{ country, code string }{
		{"US", "CA"},
		{"CA", "ON"},
		{"DE", "DE-BE"},
		{"AU", "NSW"},
		{"BR", "SP"},
		{"ES", "CA"}, // same code as US-CA, different country: the pair is what matters
	}
	names := make(map[string]string, len(pairs))
	for _, p := range pairs {
		gID, gName := stateByPair("godo", p.country, p.code)
		oID, oName := stateByPair("reference", p.country, p.code)
		if gName == "" || oName == "" {
			t.Errorf("%s/%s resolved to an empty name: godo %q, reference %q", p.country, p.code, gName, oName)
		}
		if gName != oName {
			t.Errorf("%s/%s resolves to different names: godo %q (id %d), reference %q (id %d)",
				p.country, p.code, gName, gID, oName, oID)
		} else {
			t.Logf("%s/%s -> %q on both (godo id %d, reference id %d)", p.country, p.code, gName, gID, oID)
		}
		names[p.country+"/"+p.code] = gName
	}
	// 'CA' must not be a global unique key: the same code names different
	// states in different countries on both systems.
	if names["US/CA"] == names["ES/CA"] {
		t.Errorf("US/CA and ES/CA resolve to the same name %q; the (country code, state code) pair is not being scoped by country", names["US/CA"])
	}

	// --- round-trip a partner's state_id resolved by the pair, not by id. ---
	suffix := time.Now().UnixNano()
	name := fmt.Sprintf("ZQ7R1e-Partner-%d", suffix)
	gStateID, _ := stateByPair("godo", "US", "CA")
	oStateID, oStateName := stateByPair("reference", "US", "CA")
	gCountryID := countryByCode("godo", "US")
	oCountryID := countryByCode("reference", "US")

	var gID, oID int64
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if gID != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gID)
		}
		if oID != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oID)
		}
	})

	gID = cfCreate(t, h, "godo", "res.partner", map[string]interface{}{
		"name": name, "country_id": gCountryID, "state_id": gStateID,
	})
	oID = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": name, "country_id": oCountryID, "state_id": oStateID,
	})

	gRow := cfRead(t, h, "godo", "res.partner", gID, []string{"name", "state_id"})
	oRow := cfRead(t, h, "odoo", "res.partner", oID, []string{"name", "state_id"})
	if got := m2oIDOrZero(gRow["state_id"]); got != gStateID {
		t.Errorf("godo res.partner id %d state_id = %d, want %d", gID, got, gStateID)
	}
	if got := m2oIDOrZero(oRow["state_id"]); got != oStateID {
		t.Errorf("reference res.partner id %d state_id = %d, want %d", oID, got, oStateID)
	}

	// The pointers must resolve to the same state name, not merely to the same
	// id or to an empty target.
	gTarget := cfRead(t, h, "godo", "res.country.state", gStateID, []string{"name", "code"})
	oTarget := cfRead(t, h, "odoo", "res.country.state", oStateID, []string{"name", "code"})
	if cfString(gTarget["name"]) != cfString(oTarget["name"]) || cfString(gTarget["code"]) != cfString(oTarget["code"]) {
		t.Errorf("state_id targets diverge: godo %v, reference %v", gTarget, oTarget)
	}
	if cfString(gTarget["name"]) != oStateName {
		t.Errorf("godo state_id target name = %q, want the reference's %q", cfString(gTarget["name"]), oStateName)
	}
}
