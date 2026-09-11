package compatdiff

import (
	"fmt"
	"strings"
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

// TestDifferentialUserCopy compares copying a res.users on both systems. The
// reference declares password copy=False, so the copy is created without the
// source's credential and the copy cannot authenticate with the original
// password; res.users.copy_data also renames the copy's login and name with a
// " (copy)" suffix. godo used to carry the stored hash into the copy, which let
// the copy log in with the source's password.
func TestDifferentialUserCopy(t *testing.T) {
	h := setupRecordAPIHarness(t)

	stamp := time.Now().UnixNano()
	password := "Diff-copy-secret-1"
	sourceLogin := fmt.Sprintf("%s-copy-src-%d", seedPrefix, stamp)
	values := map[string]interface{}{"name": seedPrefix + " Copy Source", "login": sourceLogin, "password": password}

	godoCreate, godoClass, err := h.godoExecuteKW(t, "res.users", "create", []interface{}{values}, nil)
	if err != nil || godoClass != nil {
		t.Fatalf("godo create source user: %v %+v", err, godoClass)
	}
	odooCreate, odooClass, err := h.odooExecuteKW(t, "res.users", "create", []interface{}{values}, nil)
	if err != nil || odooClass != nil {
		t.Fatalf("reference create source user: %v %+v", err, odooClass)
	}
	godoSourceID, odooSourceID := firstID(godoCreate), firstID(odooCreate)

	godoIDs := []int64{godoSourceID}
	odooIDs := []int64{odooSourceID}
	t.Cleanup(func() {
		for _, id := range godoIDs {
			_, _, _ = h.godoExecuteKW(t, "res.users", "unlink", []interface{}{[]interface{}{id}}, nil)
		}
		for _, id := range odooIDs {
			// A user delegates to a partner; drop the partner too, tolerating
			// that the reference may already have removed it with the user.
			partner, _, _ := h.odooExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{id}}, map[string]interface{}{"fields": []interface{}{"partner_id"}})
			_, _, _ = h.odooExecuteKW(t, "res.users", "unlink", []interface{}{[]interface{}{id}}, nil)
			if rows, ok := partner.([]interface{}); ok && len(rows) == 1 {
				if pair, ok := rows[0].(map[string]interface{})["partner_id"].([]interface{}); ok && len(pair) > 0 {
					_, _, _ = h.odooExecuteKW(t, "res.partner", "unlink", []interface{}{[]interface{}{pair[0]}}, nil)
				}
			}
		}
	})

	godoCopy, godoClass, err := h.godoExecuteKW(t, "res.users", "copy", []interface{}{godoSourceID}, nil)
	if err != nil || godoClass != nil {
		t.Fatalf("godo copy: %v %+v", err, godoClass)
	}
	odooCopy, odooClass, err := h.odooExecuteKW(t, "res.users", "copy", []interface{}{odooSourceID}, nil)
	if err != nil || odooClass != nil {
		t.Fatalf("reference copy: %v %+v", err, odooClass)
	}
	godoCopyID, odooCopyID := firstID(godoCopy), firstID(odooCopy)
	godoIDs = append(godoIDs, godoCopyID)
	odooIDs = append(odooIDs, odooCopyID)

	copyLogin := sourceLogin + " (copy)"

	t.Run("the copy's login is renamed", func(t *testing.T) {
		kwargs := map[string]interface{}{"fields": []interface{}{"login", "password", "name"}}
		godoRows, godoClass, err := h.godoExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{godoCopyID}}, kwargs)
		if err != nil || godoClass != nil {
			t.Fatalf("godo read copy: %v %+v", err, godoClass)
		}
		odooRows, odooClass, err := h.odooExecuteKW(t, "res.users", "read", []interface{}{[]interface{}{odooCopyID}}, kwargs)
		if err != nil || odooClass != nil {
			t.Fatalf("reference read copy: %v %+v", err, odooClass)
		}
		h.compareRecordResult(t, "copy-login", loginsOf(godoRows), loginsOf(odooRows))
		h.compareRecordResult(t, "copy-password", passwordsOf(godoRows), passwordsOf(odooRows))
		h.compareRecordResult(t, "copy-name", namesOf(godoRows), namesOf(odooRows))
		t.Logf("copy read: godo=%v reference=%v", godoRows, odooRows)
		if got := loginsOf(godoRows); len(got) != 1 || got[0] != copyLogin {
			t.Errorf("godo copy login = %v, want %q", got, copyLogin)
		}
	})

	t.Run("the copy cannot authenticate with the original password", func(t *testing.T) {
		// Control: the source still authenticates, so a rejected copy login is
		// caused by the missing credential, not by a wrong password.
		if _, err := (&GodoAdapter{BaseURL: h.godo.BaseURL}).Login(h.ctx, sourceLogin, password); err != nil {
			t.Fatalf("control: godo source user cannot log in with its own password: %v", err)
		}
		_, godoCopyErr := (&GodoAdapter{BaseURL: h.godo.BaseURL}).Login(h.ctx, copyLogin, password)
		odooCopyUID := h.odooAuthenticateRaw(t, copyLogin, password)
		odooSourceUID := h.odooAuthenticateRaw(t, sourceLogin, password)
		t.Logf("authenticate copy: godo err=%v reference uid=%v; source reference uid=%v", godoCopyErr, odooCopyUID, odooSourceUID)
		if godoCopyErr == nil {
			t.Errorf("godo copy %q authenticated with the source's password; the reference's copy has no credential", copyLogin)
		}
		if odooCopyUID != false {
			t.Errorf("reference copy authenticated with the source's password (uid=%v); the pinned reference must not", odooCopyUID)
		}
		if asInt64(odooSourceUID) != odooSourceID {
			t.Errorf("control: reference source user authenticated as %v, want %d", odooSourceUID, odooSourceID)
		}
	})
}

// odooAuthenticateRaw answers common.authenticate, returning the reference's
// raw result: a uid on success or false when the credentials are rejected.
func (h *diffHarness) odooAuthenticateRaw(t *testing.T, login, password string) interface{} {
	t.Helper()
	result, class, err := h.rawJSONRPC(t, strings.TrimRight(h.odoo.BaseURL, "/")+"/jsonrpc", "", map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{
			"service": "common", "method": "authenticate",
			"args": []interface{}{h.odoo.DB, login, password, map[string]interface{}{}},
		},
	})
	if err != nil {
		t.Fatalf("reference authenticate transport failure: %v", err)
	}
	if class != nil {
		t.Fatalf("reference authenticate raised: %+v", class)
	}
	return result
}

// loginsOf projects read rows to their login values.
func loginsOf(rows interface{}) []interface{} {
	list, _ := rows.([]interface{})
	out := make([]interface{}, 0, len(list))
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			out = append(out, record["login"])
		}
	}
	return out
}

// namesOf projects read rows to their name values.
func namesOf(rows interface{}) []interface{} {
	list, _ := rows.([]interface{})
	out := make([]interface{}, 0, len(list))
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			out = append(out, record["name"])
		}
	}
	return out
}
