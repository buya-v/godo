package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestDifferentialModelConstraints compares the model constraints godo
// registers with the pinned reference's. godo carried example constraints the
// reference does not have -- a unique partner email and an email-format check
// -- and treated a partner named "" as nameless; the reference accepts all
// three, and refuses only a partner with no name and a duplicate login.
func TestDifferentialModelConstraints(t *testing.T) {
	h := setupRecordAPIHarness(t)
	stamp := time.Now().UnixNano()
	email := fmt.Sprintf("zq7diff-constraint-%d@example.com", stamp)

	create := func(t *testing.T, godo bool, model string, values map[string]interface{}) (int64, *rpcErrorClass) {
		t.Helper()
		call := h.odooExecuteKW
		if godo {
			call = h.godoExecuteKW
		}
		result, class, err := call(t, model, "create", []interface{}{values}, nil)
		if err != nil {
			t.Fatalf("create %s transport failure: %v", model, err)
		}
		if class != nil {
			return 0, class
		}
		id := firstID(result)
		t.Cleanup(func() { _, _, _ = call(t, model, "unlink", []interface{}{[]interface{}{id}}, nil) })
		return id, nil
	}

	accepted := []struct {
		scenario string
		values   map[string]interface{}
	}{
		{"duplicate-email-first", map[string]interface{}{"name": seedPrefix + " Constraint A", "email": email}},
		{"duplicate-email-second", map[string]interface{}{"name": seedPrefix + " Constraint B", "email": email}},
		{"malformed-email", map[string]interface{}{"name": seedPrefix + " Constraint C", "email": "not-an-email"}},
		{"empty-name", map[string]interface{}{"name": ""}},
	}
	for _, tt := range accepted {
		t.Run(tt.scenario, func(t *testing.T) {
			_, godoErr := create(t, true, "res.partner", tt.values)
			_, refErr := create(t, false, "res.partner", tt.values)
			if refErr != nil {
				t.Fatalf("the pinned reference no longer accepts %s: %+v", tt.scenario, refErr)
			}
			if godoErr != nil {
				t.Fatalf("godo refuses %s, which the reference accepts: %+v", tt.scenario, godoErr)
			}
			t.Logf("equivalent: both accept %s", tt.scenario)
		})
	}

	login := fmt.Sprintf("zq7diff-constraint-%d", stamp)
	refused := []struct {
		scenario string
		model    string
		values   map[string]interface{}
		setup    map[string]interface{}
	}{
		{"partner-without-name", "res.partner", map[string]interface{}{"email": email}, nil},
		{"duplicate-login", "res.users", map[string]interface{}{"name": seedPrefix + " Login Twin", "login": login},
			map[string]interface{}{"name": seedPrefix + " Login", "login": login, "password": "Diff-pass-1"}},
	}
	for _, tt := range refused {
		t.Run(tt.scenario, func(t *testing.T) {
			if tt.setup != nil {
				for _, godo := range []bool{true, false} {
					if _, class := create(t, godo, tt.model, tt.setup); class != nil {
						t.Fatalf("setup on godo=%v failed: %+v", godo, class)
					}
				}
			}
			_, godoErr := create(t, true, tt.model, tt.values)
			_, refErr := create(t, false, tt.model, tt.values)
			if refErr == nil || refErr.Name != "odoo.exceptions.ValidationError" {
				t.Fatalf("the pinned reference no longer refuses %s with ValidationError: %+v", tt.scenario, refErr)
			}
			if godoErr == nil || godoErr.Name != refErr.Name || godoErr.Code != refErr.Code {
				t.Fatalf("%s diverges: godo %+v vs reference %+v", tt.scenario, godoErr, refErr)
			}
			t.Logf("equivalent: both refuse %s with %s", tt.scenario, godoErr.Name)
		})
	}
}
