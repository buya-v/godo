package compatdiff

import (
	"fmt"
	"testing"
	"time"
)

// TestDifferentialUserPasswordField compares res.users.password on both
// systems. In the reference it is a non-stored computed field: it reads as "",
// a search leaf on it is ignored, and sorting or grouping by it raises
// builtins.ValueError. godo stored it in a plain column and returned the stored
// value on every read path, so these scenarios pin the reference's behaviour.
func TestDifferentialUserPasswordField(t *testing.T) {
	h := setupRecordAPIHarness(t)

	login := fmt.Sprintf("%s-cred-%d", seedPrefix, time.Now().UnixNano())
	values := map[string]interface{}{"name": seedPrefix + " Credential User", "login": login, "password": "Diff-secret-1"}

	godoResult, godoClass, err := h.godoExecuteKW(t, "res.users", "create", []interface{}{values}, nil)
	if err != nil || godoClass != nil {
		t.Fatalf("godo create user: %v %+v", err, godoClass)
	}
	odooResult, odooClass, err := h.odooExecuteKW(t, "res.users", "create", []interface{}{values}, nil)
	if err != nil || odooClass != nil {
		t.Fatalf("reference create user: %v %+v", err, odooClass)
	}
	godoID, odooID := firstID(godoResult), firstID(odooResult)
	t.Cleanup(func() {
		_, _, _ = h.godoExecuteKW(t, "res.users", "unlink", []interface{}{[]interface{}{godoID}}, nil)
		partner, _, _ := h.odooExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{odooID}}, map[string]interface{}{"fields": []interface{}{"partner_id"}})
		_, _, _ = h.odooExecuteKW(t, "res.users", "unlink", []interface{}{[]interface{}{odooID}}, nil)
		if rows, ok := partner.([]interface{}); ok && len(rows) == 1 {
			if pair, ok := rows[0].(map[string]interface{})["partner_id"].([]interface{}); ok && len(pair) > 0 {
				_, _, _ = h.odooExecuteKW(t, "res.partner", "unlink", []interface{}{[]interface{}{pair[0]}}, nil)
			}
		}
	})

	t.Run("read returns an empty password", func(t *testing.T) {
		kwargs := map[string]interface{}{"fields": []interface{}{"login", "password"}}
		godoRows, godoClass, err := h.godoExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{godoID}}, kwargs)
		if err != nil || godoClass != nil {
			t.Fatalf("godo read: %v %+v", err, godoClass)
		}
		odooRows, odooClass, err := h.odooExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{odooID}}, kwargs)
		if err != nil || odooClass != nil {
			t.Fatalf("reference read: %v %+v", err, odooClass)
		}
		h.compareRecordResult(t, "read-password", passwordsOf(godoRows), passwordsOf(odooRows))
	})

	t.Run("a search leaf on the password is ignored", func(t *testing.T) {
		domain := func(guess string) []interface{} {
			return []interface{}{[]interface{}{"login", "=", login}, []interface{}{"password", "=", guess}}
		}
		for _, guess := range []string{"Diff-secret-1", "wrong-guess"} {
			godoIDs, godoClass, err := h.godoExecuteKW(t, "res.users", "search", []interface{}{domain(guess)}, nil)
			if err != nil || godoClass != nil {
				t.Fatalf("godo search: %v %+v", err, godoClass)
			}
			odooIDs, odooClass, err := h.odooExecuteKW(t, "res.users", "search", []interface{}{domain(guess)}, nil)
			if err != nil || odooClass != nil {
				t.Fatalf("reference search: %v %+v", err, odooClass)
			}
			h.compareRecordResult(t, "search-password-"+guess, resultLen(godoIDs), resultLen(odooIDs))
			if resultLen(godoIDs) != 1 {
				t.Errorf("godo search with password guess %q found %d users, want 1", guess, resultLen(godoIDs))
			}
		}
	})

	t.Run("sorting or grouping by the password raises ValueError", func(t *testing.T) {
		calls := []struct {
			scenario string
			method   string
			args     []interface{}
			kwargs   map[string]interface{}
		}{
			{"order-by-password", "search", []interface{}{[]interface{}{[]interface{}{"login", "=", login}}}, map[string]interface{}{"order": "password"}},
			{"group-by-password", "read_group", []interface{}{[]interface{}{}, []interface{}{"login"}, []interface{}{"password"}}, nil},
		}
		for _, call := range calls {
			_, godoClass, err := h.godoExecuteKW(t, "res.users", call.method, call.args, call.kwargs)
			if err != nil {
				t.Fatalf("godo %s transport failure: %v", call.scenario, err)
			}
			_, odooClass, err := h.odooExecuteKW(t, "res.users", call.method, call.args, call.kwargs)
			if err != nil {
				t.Fatalf("reference %s transport failure: %v", call.scenario, err)
			}
			if godoClass == nil || odooClass == nil {
				t.Fatalf("%s: expected both sides to raise, got godo=%+v reference=%+v", call.scenario, godoClass, odooClass)
			}
			if godoClass.Name != odooClass.Name || godoClass.Code != odooClass.Code || godoClass.Message != odooClass.Message {
				t.Errorf("%s diverges: godo=%+v reference=%+v", call.scenario, godoClass, odooClass)
				continue
			}
			t.Logf("equivalent: %s raises %s on both systems", call.scenario, godoClass.Name)
		}
	})
}

// passwordsOf projects read rows to their password values.
func passwordsOf(rows interface{}) []interface{} {
	list, _ := rows.([]interface{})
	out := make([]interface{}, 0, len(list))
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			out = append(out, record["password"])
		}
	}
	return out
}
