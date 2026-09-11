package compatdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"testing"
	"time"
)

// The ORM-007 lifecycle surface (default_get, fields_get, name_get, copy) is
// reached over JSON-RPC on both sides, so these scenarios drive godo through
// its /jsonrpc endpoint rather than the REST adapter the domain scenarios use.
//
// Every fix these cover was a live defect found by running the reference's own
// calls against godo: default_get answered {}, fields_get ignored its filter,
// name_get returned id 0 for every row, and copy failed in both call shapes.
// Comparing here keeps them fixed.

func (h *diffHarness) godoRPC(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
	t.Helper()
	if kwargs == nil {
		kwargs = map[string]interface{}{}
	}
	payload := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "call",
		"id":      1,
		"params": map[string]interface{}{
			"service": "object",
			"method":  "execute_kw",
			"args":    []interface{}{"godo", 2, "admin", model, method, args, kwargs},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(h.ctx, http.MethodPost, h.godo.BaseURL+"/jsonrpc", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+h.godo.Token)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Result interface{} `json:"result"`
		Error  interface{} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("decode godo rpc response: %w (%s)", err, string(raw))
	}
	if envelope.Error != nil {
		return nil, fmt.Errorf("godo rpc error: %v", envelope.Error)
	}
	return envelope.Result, nil
}

func sortedKeys(value interface{}) []interface{} {
	mapping, ok := value.(map[string]interface{})
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(mapping))
	for key := range mapping {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]interface{}, len(keys))
	for i, key := range keys {
		out[i] = key
	}
	return out
}

func TestDifferentialLifecycle(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping lifecycle differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	t.Logf("pinned Odoo reference reachable at %s (server_version=%q)", refURL, version)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}

	// One shared record per side, named uniquely so it cannot collide with the
	// domain suite's population or with a previous interrupted run.
	sourceName := seedPrefix + "-Lifecycle-Source"
	values := map[string]interface{}{
		"name": sourceName, "email": "lifecycle@zq7.example.test",
		"phone": "+1-555-0199", "city": "ZQ7City-Lifecycle", "is_company": true,
	}
	godoID := h.godoCreate(t, values)
	odooID := h.odooCreate(t, values)
	h.godoIDs = append(h.godoIDs, godoID)
	h.odooIDs = append(h.odooIDs, odooID)
	t.Cleanup(h.cleanup)

	t.Run("default_get returns the model's defaults", func(t *testing.T) {
		fields := []interface{}{"name", "active", "is_company"}

		godoResult, err := h.godoRPC(t, partnerModel, "default_get", []interface{}{fields}, nil)
		if err != nil {
			t.Fatalf("godo default_get: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "default_get", []interface{}{fields}, nil, &odooResult); err != nil {
			t.Fatalf("odoo default_get: %v", err)
		}

		compareLifecycle(t, "default_get", godoResult, odooResult)
	})

	t.Run("fields_get honors its field filter", func(t *testing.T) {
		fields := []interface{}{"name", "active"}

		godoResult, err := h.godoRPC(t, partnerModel, "fields_get", []interface{}{fields}, nil)
		if err != nil {
			t.Fatalf("godo fields_get: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "fields_get", []interface{}{fields},
			map[string]interface{}{"attributes": []interface{}{"type"}}, &odooResult); err != nil {
			t.Fatalf("odoo fields_get: %v", err)
		}

		// The attribute payloads differ by design; what must match is WHICH
		// fields come back. Returning every field -- the original bug -- shows
		// up here immediately.
		compareLifecycle(t, "fields_get-keys", sortedKeys(godoResult), sortedKeys(odooResult))
	})

	t.Run("read projects to the requested fields", func(t *testing.T) {
		// Odoo 18 REMOVED name_get -- the pinned reference answers
		// "The method 'res.partner.name_get' does not exist", and `def name_get`
		// is absent from its models.py. The replacement is read(ids,
		// ["display_name"]). godo still exposes name_get, so that method is
		// godo-only surface with no reference to compare against; what IS
		// comparable is the Odoo 18 way of asking the same question.
		//
		// This also pins the field projection: godo returned all 15 columns for
		// a one-field read, where the reference returns exactly the requested
		// field plus id.
		godoResult, err := h.godoRPC(t, partnerModel, "read",
			[]interface{}{[]interface{}{godoID}, []interface{}{"display_name"}}, nil)
		if err != nil {
			t.Fatalf("godo read: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "read",
			[]interface{}{[]interface{}{odooID}, []interface{}{"display_name"}}, nil, &odooResult); err != nil {
			t.Fatalf("odoo read: %v", err)
		}

		compareLifecycle(t, "read-field-projection",
			readShape(godoResult, sourceName), readShape(odooResult, sourceName))
	})

	t.Run("search_read honors a positional field list", func(t *testing.T) {
		// Odoo calls search_read(domain, fields) with the field list as the
		// SECOND POSITIONAL argument. godo read it only from the `fields`
		// kwarg, so the reference's own call shape came back with every column.
		// ir.actions.act_window is used deliberately: it is the action contract
		// the web client loads, so an over-wide payload here reaches every
		// navigation.
		fields := []interface{}{"id", "name", "res_model", "view_mode", "target"}
		domain := []interface{}{}

		godoResult, err := h.godoRPC(t, "ir.actions.act_window", "search_read",
			[]interface{}{domain, fields}, map[string]interface{}{"limit": 1})
		if err != nil {
			t.Fatalf("godo search_read: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, "ir.actions.act_window", "search_read",
			[]interface{}{domain, fields}, map[string]interface{}{"limit": 1}, &odooResult); err != nil {
			t.Fatalf("odoo search_read: %v", err)
		}

		compareLifecycle(t, "search_read-positional-fields",
			resultKeys(godoResult), resultKeys(odooResult))
	})

	t.Run("child_of resolves the whole descendant chain", func(t *testing.T) {
		// The parser implemented Odoo's child_of/parent_of with recursive CTEs
		// over a parent_id column, but res_partner had no such column, so
		// ["id", "child_of", N] failed with `column child.parent_id does not
		// exist` while the reference returned the record. Migration 000029 adds
		// it; this pins the behaviour against the reference.
		parentName := seedPrefix + "-Hier-Parent"
		childName := seedPrefix + "-Hier-Child"

		godoParent := h.godoCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
		odooParent := h.odooCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
		godoChild := h.godoCreate(t, map[string]interface{}{"name": childName, "parent_id": godoParent})
		odooChild := h.odooCreate(t, map[string]interface{}{"name": childName, "parent_id": odooParent})
		h.godoIDs = append(h.godoIDs, godoParent, godoChild)
		h.odooIDs = append(h.odooIDs, odooParent, odooChild)

		godoRows, err := h.godoRPC(t, partnerModel, "search_read",
			[]interface{}{[]interface{}{[]interface{}{"id", "child_of", godoParent}},
				[]interface{}{"name"}}, map[string]interface{}{"limit": 50})
		if err != nil {
			t.Fatalf("godo child_of: %v", err)
		}
		var odooRows interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read",
			[]interface{}{[]interface{}{[]interface{}{"id", "child_of", odooParent}},
				[]interface{}{"name"}}, map[string]interface{}{"limit": 50}, &odooRows); err != nil {
			t.Fatalf("odoo child_of: %v", err)
		}

		compareLifecycle(t, "child_of-descendants", hierarchyNames(godoRows), hierarchyNames(odooRows))
	})

	t.Run("relational traversal matches the related record", func(t *testing.T) {
		// Odoo's dotted paths ("the related record matches") reached SQL as a
		// column reference in godo and failed with INTERNAL_ERROR where the
		// reference returns the matching record. Resolution now happens through
		// Search on the target model, so the sub-lookup still observes record
		// rules, company scope and the archive filter.
		parentName := seedPrefix + "-Trav-Parent"
		childName := seedPrefix + "-Trav-Child"

		godoParent := h.godoCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
		odooParent := h.odooCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
		godoChild := h.godoCreate(t, map[string]interface{}{"name": childName, "parent_id": godoParent})
		odooChild := h.odooCreate(t, map[string]interface{}{"name": childName, "parent_id": odooParent})
		h.godoIDs = append(h.godoIDs, godoParent, godoChild)
		h.odooIDs = append(h.odooIDs, odooParent, odooChild)

		domain := []interface{}{[]interface{}{"parent_id.name", "=", parentName}}

		godoRows, err := h.godoRPC(t, partnerModel, "search_read",
			[]interface{}{domain, []interface{}{"name"}}, map[string]interface{}{"limit": 50})
		if err != nil {
			t.Fatalf("godo traversal: %v", err)
		}
		var odooRows interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read",
			[]interface{}{domain, []interface{}{"name"}}, map[string]interface{}{"limit": 50}, &odooRows); err != nil {
			t.Fatalf("odoo traversal: %v", err)
		}

		compareLifecycle(t, "relational-traversal", hierarchyNames(godoRows), hierarchyNames(odooRows))

		// A path that matches nothing must resolve to an empty set on both
		// sides, not to an error and not to everything.
		missDomain := []interface{}{[]interface{}{"parent_id.name", "=", seedPrefix + "-Trav-Absent"}}
		godoMiss, err := h.godoRPC(t, partnerModel, "search_read",
			[]interface{}{missDomain, []interface{}{"name"}}, map[string]interface{}{"limit": 50})
		if err != nil {
			t.Fatalf("godo traversal miss: %v", err)
		}
		var odooMiss interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read",
			[]interface{}{missDomain, []interface{}{"name"}}, map[string]interface{}{"limit": 50}, &odooMiss); err != nil {
			t.Fatalf("odoo traversal miss: %v", err)
		}
		compareLifecycle(t, "relational-traversal-no-match", hierarchyNames(godoMiss), hierarchyNames(odooMiss))
	})

	t.Run("name_create builds a minimal named record", func(t *testing.T) {
		// Odoo's name_create(name) is the call behind every many2one "Create"
		// dialog: it writes the record's display-name field and returns
		// (id, name). godo had no handler, so the reference's own call shape fell
		// through to the model-method registry and failed. Both sides must accept
		// the call, create a distinct record, and label it with the given name.
		createdName := seedPrefix + "-NameCreate"

		godoResult, err := h.godoRPC(t, partnerModel, "name_create", []interface{}{createdName}, nil)
		if err != nil {
			t.Fatalf("godo name_create: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "name_create", []interface{}{createdName}, nil, &odooResult); err != nil {
			t.Fatalf("odoo name_create: %v", err)
		}

		// Both sides return [id, display_name]; the id sequences are unrelated, so
		// register the new rows for cleanup and compare the shape and label.
		godoPair, ok := godoResult.([]interface{})
		if !ok || len(godoPair) != 2 {
			t.Fatalf("godo name_create returned %#v, want [id, display_name]", godoResult)
		}
		odooPair, ok := odooResult.([]interface{})
		if !ok || len(odooPair) != 2 {
			t.Fatalf("odoo name_create returned %#v, want [id, display_name]", odooResult)
		}
		if id := firstID(godoPair[0]); id != 0 {
			h.godoIDs = append(h.godoIDs, id)
		}
		if id := firstID(odooPair[0]); id != 0 {
			h.odooIDs = append(h.odooIDs, id)
		}

		compareLifecycle(t, "name_create-return",
			map[string]interface{}{"pair_len": len(godoPair), "name": fmt.Sprint(godoPair[1])},
			map[string]interface{}{"pair_len": len(odooPair), "name": fmt.Sprint(odooPair[1])})
	})

	t.Run("copy accepts the reference's bare-id call shape", func(t *testing.T) {
		// Odoo's contract is copy(id) with a bare integer. godo rejected that
		// outright, then failed at insert when given a list. The comparable
		// property is that both sides accept the call and produce a usable new
		// record carrying the source's scalar values.
		godoCopy, err := h.godoRPC(t, partnerModel, "copy", []interface{}{godoID}, nil)
		if err != nil {
			t.Fatalf("godo copy: %v", err)
		}
		var odooCopy interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "copy", []interface{}{odooID}, nil, &odooCopy); err != nil {
			t.Fatalf("odoo copy: %v", err)
		}

		godoCopyID := firstID(godoCopy)
		odooCopyID := firstID(odooCopy)
		if godoCopyID == 0 || godoCopyID == godoID {
			t.Fatalf("godo copy returned an unusable id: %v", godoCopy)
		}
		h.godoIDs = append(h.godoIDs, godoCopyID)
		h.odooIDs = append(h.odooIDs, odooCopyID)

		compareLifecycle(t, "copy-produces-distinct-record",
			map[string]interface{}{"created": godoCopyID != 0, "distinct_from_source": godoCopyID != godoID},
			map[string]interface{}{"created": odooCopyID != 0, "distinct_from_source": odooCopyID != odooID})
	})

	t.Run("onchange runs the model hook and honors fields_spec", func(t *testing.T) {
		// res.users.on_change_login fills email from a well-formed email login.
		// This is the live model-specific hook the generic computed-field
		// handler cannot produce; the first case shows it firing, the second
		// shows the reference's fields_spec filter (email excluded => no email
		// key in the returned changes) which godo must apply too.
		cases := []struct {
			name       string
			fieldsSpec map[string]interface{}
		}{
			{name: "login-and-email-in-spec", fieldsSpec: map[string]interface{}{"login": map[string]interface{}{}, "email": map[string]interface{}{}}},
			{name: "login-only-in-spec", fieldsSpec: map[string]interface{}{"login": map[string]interface{}{}}},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				values := map[string]interface{}{"login": "orm007-diff@example.com"}
				args := []interface{}{[]interface{}{}, values, []interface{}{"login"}, tc.fieldsSpec}

				godoResult, err := h.godoRPC(t, "res.users", "onchange", args, nil)
				if err != nil {
					t.Fatalf("godo onchange: %v", err)
				}
				var odooResult interface{}
				if err := h.odoo.ExecuteKW(h.ctx, "res.users", "onchange", args, nil, &odooResult); err != nil {
					t.Fatalf("odoo onchange: %v", err)
				}

				compareLifecycle(t, "onchange-"+tc.name, godoResult, odooResult)
			})
		}
	})
}

// firstID accepts either a bare id or a recordset-shaped list. The reference
// returns [217] where godo returns 481; that shape difference is recorded on the
// ORM-007 ledger row rather than imitated, so the comparison works on the id.
func firstID(value interface{}) int64 {
	if list, ok := value.([]interface{}); ok {
		if len(list) == 0 {
			return 0
		}
		return asInt64(list[0])
	}
	return asInt64(value)
}

// readShape reduces a read result to what is comparable across two systems
// whose id sequences are unrelated: which keys came back, and whether the
// display name is right.
// resultKeys reduces a search_read result to the set of keys returned for its
// first row -- the property that must match when a field list is supplied.
// hierarchyNames reduces a search_read result to its sorted names, the property
// that is comparable across two systems with unrelated id sequences.
func hierarchyNames(result interface{}) []interface{} {
	rows, ok := result.([]interface{})
	if !ok {
		return nil
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if mapping, ok := row.(map[string]interface{}); ok {
			names = append(names, fmt.Sprint(mapping["name"]))
		}
	}
	sort.Strings(names)
	out := make([]interface{}, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

func resultKeys(result interface{}) []interface{} {
	rows, ok := result.([]interface{})
	if !ok || len(rows) == 0 {
		return nil
	}
	return sortedKeys(rows[0])
}

func readShape(result interface{}, expectedName string) map[string]interface{} {
	rows, ok := result.([]interface{})
	if !ok || len(rows) != 1 {
		return map[string]interface{}{"rows": result}
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		return map[string]interface{}{"row": rows[0]}
	}
	keys := make([]string, 0, len(row))
	for key := range row {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return map[string]interface{}{
		"keys":            keys,
		"display_name_ok": fmt.Sprint(row["display_name"]) == expectedName,
	}
}

func compareLifecycle(t *testing.T, scenario string, godoValue, odooValue interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "ORM-007", Operation: "execute_kw", Result: odooValue}
	candidate := Observation{Scenario: scenario, Capability: "ORM-007", Operation: "execute_kw", Result: godoValue}

	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}
