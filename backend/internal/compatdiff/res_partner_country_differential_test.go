package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestResPartnerCountryDifferential pins REF-001d: res.partner.country_id is a
// stored many2one to res.country, and a partner can round-trip a country set
// through that relation.
//
// Measured read-only on the pinned reference (godo_ref_apps):
//   - res.partner.country_id is type many2one, relation res.country, string
//     "Country", store=true, required=false; a partner that has one reads the
//     value back as an [id, name] pair.
//   - res.country resolves by code: searching [["code","=","FR"]] finds France.
//     The ids are not guaranteed to agree across systems, so each side's own id
//     is used rather than a shared literal.
//   - res.partner.state_id and the non-stored country_code char exist on the
//     reference but are deliberately out of scope here (the reference seeds
//     1780 states where godo has 0, and the char country_code is a separate
//     slice).
//   - REF-001g: neither system declares a `country` char. The reference
//     declares `street` (char, "Street") instead of godo's legacy `address`
//     char, and godo now does too.
//
// Every record carries a ZQ7 prefix and is removed from both systems at the
// end.
func TestResPartnerCountryDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping res.partner country differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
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

	// --- fields_get: type, relation, label and store must match. ---
	gFields := h.bankStatementFieldSurface(t, "godo", "res.partner")
	oFields := h.bankStatementFieldSurface(t, "reference", "res.partner")
	gField, gOK := gFields["country_id"]
	oField, oOK := oFields["country_id"]
	if !gOK || !oOK {
		t.Fatalf("res.partner.country_id fields_get: godo present=%v, reference present=%v, want present on both", gOK, oOK)
	}
	if got := bankStatementFieldType(gField); got != "many2one" {
		t.Errorf("godo res.partner.country_id type = %q, want many2one", got)
	}
	if got := bankStatementFieldType(oField); got != "many2one" {
		t.Errorf("reference res.partner.country_id type = %q, want many2one", got)
	}
	if got := incotermWiringFieldRelation(gField); got != "res.country" {
		t.Errorf("godo res.partner.country_id relation = %q, want res.country", got)
	}
	if got := incotermWiringFieldRelation(oField); got != "res.country" {
		t.Errorf("reference res.partner.country_id relation = %q, want res.country", got)
	}
	if got := bankStatementFieldString(gField); got != "Country" {
		t.Errorf("godo res.partner.country_id label = %q, want %q", got, "Country")
	}
	if got := bankStatementFieldString(oField); got != "Country" {
		t.Errorf("reference res.partner.country_id label = %q, want %q", got, "Country")
	}
	if got := incotermWiringFieldStore(gField); !got {
		t.Error("godo res.partner.country_id is not stored")
	}
	if got := incotermWiringFieldStore(oField); !got {
		t.Error("reference res.partner.country_id is not stored")
	}

	// REF-001g: the legacy godo-only `country` and `address` chars are gone.
	// The reference declares neither; it declares `street` (char, "Street"),
	// which is godo's renamed address column, so the country_id relation the
	// assertions above pin still carries the country. This replaces the
	// pre-REF-001g assertion that the godo-only `country` char must remain.
	for _, side := range []string{"godo", "reference"} {
		fields := gFields
		if side == "reference" {
			fields = oFields
		}
		if _, ok := fields["country"]; ok {
			t.Errorf("%s still declares res.partner.country; REF-001g dropped it in favour of country_id", side)
		}
		if _, ok := fields["address"]; ok {
			t.Errorf("%s still declares res.partner.address; REF-001g renamed it to street", side)
		}
		street, ok := fields["street"]
		if !ok {
			t.Fatalf("%s does not declare res.partner.street", side)
		}
		if got := bankStatementFieldType(street); got != "char" {
			t.Errorf("%s res.partner.street type = %q, want char", side, got)
		}
		if got := bankStatementFieldString(street); got != "Street" {
			t.Errorf("%s res.partner.street label = %q, want %q", side, got, "Street")
		}
		if got := incotermWiringFieldStore(street); !got {
			t.Errorf("%s res.partner.street is not stored", side)
		}
	}

	// --- resolve the same country by code on each side. ---
	countryByCode := func(side, code string) (int64, string) {
		t.Helper()
		rows := cfSearchRead(t, h, side, "res.country",
			[]interface{}{[]interface{}{"code", "=", code}}, []string{"id", "name", "code"})
		if len(rows) != 1 {
			t.Fatalf("[%s] res.country code=%q returned %d rows, want exactly 1", side, code, len(rows))
		}
		return asInt64(rows[0]["id"]), cfString(rows[0]["name"])
	}
	gCountryID, gCountryName := countryByCode("godo", "FR")
	oCountryID, oCountryName := countryByCode("odoo", "FR")
	if gCountryName != oCountryName {
		t.Errorf("res.country code=FR resolves to different countries: godo %q, reference %q", gCountryName, oCountryName)
	}

	// --- round-trip a value through the new relation on both sides. ---
	suffix := time.Now().UnixNano()
	name := fmt.Sprintf("ZQ7R1d-Partner-%d", suffix)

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
		"name": name, "country_id": gCountryID,
	})
	oID = cfCreate(t, h, "odoo", "res.partner", map[string]interface{}{
		"name": name, "country_id": oCountryID,
	})

	gRow := cfRead(t, h, "godo", "res.partner", gID, []string{"name", "country_id"})
	oRow := cfRead(t, h, "odoo", "res.partner", oID, []string{"name", "country_id"})
	if got := m2oIDOrZero(gRow["country_id"]); got != gCountryID {
		t.Errorf("godo res.partner id %d country_id = %d, want %d", gID, got, gCountryID)
	}
	if got := m2oIDOrZero(oRow["country_id"]); got != oCountryID {
		t.Errorf("reference res.partner id %d country_id = %d, want %d", oID, got, oCountryID)
	}

	// The pointers must resolve to the same country, not merely to the same id
	// or to an empty target.
	gTarget := cfRead(t, h, "godo", "res.country", gCountryID, []string{"name", "code"})
	oTarget := cfRead(t, h, "odoo", "res.country", oCountryID, []string{"name", "code"})
	if cfString(gTarget["name"]) != cfString(oTarget["name"]) || cfString(gTarget["code"]) != cfString(oTarget["code"]) {
		t.Errorf("country_id targets diverge: godo %v, reference %v", gTarget, oTarget)
	}
}
