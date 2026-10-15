package compatdiff

import (
	"sort"
	"testing"
)

// TestDifferentialFieldsGetAttributes proves godo's fields_get reports the
// `depends`, `translate` and `company_dependent` attributes in the same SHAPE as
// the pinned Odoo 18, for res.partner.
//
// It asserts presence and decoded type, not value. The two sides legitimately
// differ in the VALUE of display_name.depends (godo's compute graph is its own,
// see docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md); that difference is a
// recorded divergence, logged on the passing path and never asserted.
//
// The call is execute_kw(fields_get, [[]]) with NO attributes argument: passing
// attributes=[] makes the reference return every field with an empty attribute
// dict, which would let this test pass for the wrong reason. The test creates
// no records, so there is nothing to prefix or purge.
func TestDifferentialFieldsGetAttributes(t *testing.T) {
	h := setupRecordAPIHarness(t)

	// One empty allfields list and nothing else, on each side.
	fieldsArgs := []interface{}{[]interface{}{}}
	fieldsOf := func(side string, raw interface{}) map[string]map[string]interface{} {
		t.Helper()
		all, ok := raw.(map[string]interface{})
		if !ok {
			t.Fatalf("%s res.partner.fields_get returned %T, want an object keyed by field name", side, raw)
		}
		out := make(map[string]map[string]interface{}, len(all))
		for name, def := range all {
			m, ok := def.(map[string]interface{})
			if !ok {
				t.Fatalf("%s res.partner.fields_get[%q] is %T, want an object", side, name, def)
			}
			out[name] = m
		}
		if len(out) == 0 {
			t.Fatalf("%s res.partner.fields_get returned no fields", side)
		}
		return out
	}

	sides := map[string]map[string]map[string]interface{}{
		"reference": fieldsOf("reference", h.callModelRPC(t, "reference", partnerModel, "fields_get", fieldsArgs)),
		"godo":      fieldsOf("godo", h.callModelRPC(t, "godo", partnerModel, "fields_get", fieldsArgs)),
	}

	for _, side := range []string{"reference", "godo"} {
		fields := sides[side]
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			def := fields[name]
			depends, present := def["depends"]
			if !present {
				t.Errorf("%s res.partner.%s has no depends key", side, name)
			} else if _, isArray := depends.([]interface{}); !isArray {
				t.Errorf("%s res.partner.%s depends decoded as %T (%v), want a JSON array", side, name, depends, depends)
			}
			cd, present := def["company_dependent"]
			if !present {
				t.Errorf("%s res.partner.%s has no company_dependent key", side, name)
			} else if _, isBool := cd.(bool); !isBool {
				t.Errorf("%s res.partner.%s company_dependent decoded as %T (%v), want a boolean", side, name, cd, cd)
			}
		}
		t.Logf("%s res.partner: %d fields checked for depends (array) and company_dependent (bool)", side, len(fields))
	}

	for _, side := range []string{"reference", "godo"} {
		fields := sides[side]
		name, ok := fields["name"]
		if !ok {
			t.Errorf("%s res.partner has no name field", side)
		} else if tr, present := name["translate"]; !present {
			t.Errorf("%s res.partner.name has no translate key (type %v)", side, name["type"])
		} else if _, isBool := tr.(bool); !isBool {
			t.Errorf("%s res.partner.name translate decoded as %T, want a boolean", side, tr)
		}
		company, ok := fields["company_id"]
		if !ok {
			t.Errorf("%s res.partner has no company_id field", side)
		} else if tr, present := company["translate"]; present {
			t.Errorf("%s res.partner.company_id (type %v) carries translate=%v; the key must be absent on non-char/html/text fields",
				side, company["type"], tr)
		}
	}

	// Recorded divergence: the value of display_name.depends is not asserted.
	t.Logf("RECORDED DIVERGENCE (value, not asserted) res.partner.display_name.depends: reference=%v godo=%v",
		sides["reference"]["display_name"]["depends"], sides["godo"]["display_name"]["depends"])
}
