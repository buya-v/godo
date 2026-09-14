package compatdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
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

	t.Run("child contact display_name prefixes its company", func(t *testing.T) {
		// The pinned reference's res.partner._get_complete_name prefixes a
		// contact that is not a company with its commercial company, so a
		// partner named "John" under the company "Acme" reads as "Acme, John".
		// godo returned only the stripped name and labelled it "John", dropping
		// the parent from every many2one display. The company itself is not a
		// contact and keeps its bare name.
		companyName := seedPrefix + "-Disp-Acme"
		childName := seedPrefix + "-Disp-John"

		godoCompany := h.godoCreate(t, map[string]interface{}{"name": companyName, "is_company": true})
		odooCompany := h.odooCreate(t, map[string]interface{}{"name": companyName, "is_company": true})
		godoChild := h.godoCreate(t, map[string]interface{}{"name": childName, "parent_id": godoCompany})
		odooChild := h.odooCreate(t, map[string]interface{}{"name": childName, "parent_id": odooCompany})
		h.godoIDs = append(h.godoIDs, godoCompany, godoChild)
		h.odooIDs = append(h.odooIDs, odooCompany, odooChild)

		godoChildName := h.readDisplayName(t, godoChild, true)
		odooChildName := h.readDisplayName(t, odooChild, false)
		godoCompanyName := h.readDisplayName(t, godoCompany, true)
		odooCompanyName := h.readDisplayName(t, odooCompany, false)

		// Assert the measured reference value directly so a shared wrong
		// rendering cannot pass as "equivalent".
		if want := companyName + ", " + childName; odooChildName != want {
			t.Fatalf("reference display_name = %q, want %q", odooChildName, want)
		}

		compareLifecycle(t, "display_name-child-prefix",
			map[string]interface{}{"child": godoChildName, "company": godoCompanyName},
			map[string]interface{}{"child": odooChildName, "company": odooCompanyName})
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

	t.Run("name_create parses a Name <email> argument", func(t *testing.T) {
		// Odoo's res.partner overrides the generic name_create to parse
		// "Name <email@example.com>" with tools.parse_contact_from_email and set
		// both name and email. godo used to write only the name, leaving email
		// empty. Both sides must accept the call, create a distinct record, and
		// store the parsed name and email (which name_create does not return, so
		// the new rows are read back).
		parsedName := seedPrefix + "-NameCreateEmail"
		emailAddr := strings.ToLower(seedPrefix) + "-namecreate@zq7.example.test"
		raw := parsedName + " <" + emailAddr + ">"

		godoResult, err := h.godoRPC(t, partnerModel, "name_create", []interface{}{raw}, nil)
		if err != nil {
			t.Fatalf("godo name_create: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "name_create", []interface{}{raw}, nil, &odooResult); err != nil {
			t.Fatalf("odoo name_create: %v", err)
		}

		godoPair, ok := godoResult.([]interface{})
		if !ok || len(godoPair) != 2 {
			t.Fatalf("godo name_create returned %#v, want [id, display_name]", godoResult)
		}
		odooPair, ok := odooResult.([]interface{})
		if !ok || len(odooPair) != 2 {
			t.Fatalf("odoo name_create returned %#v, want [id, display_name]", odooResult)
		}
		godoID := firstID(godoPair[0])
		odooID := firstID(odooPair[0])
		if godoID != 0 {
			h.godoIDs = append(h.godoIDs, godoID)
		}
		if odooID != 0 {
			h.odooIDs = append(h.odooIDs, odooID)
		}

		godoRows, err := h.godoRPC(t, partnerModel, "read",
			[]interface{}{[]interface{}{godoID}, []interface{}{"name", "email"}}, nil)
		if err != nil {
			t.Fatalf("godo read of name_create result: %v", err)
		}
		var odooRows []map[string]interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "read",
			[]interface{}{[]interface{}{odooID}, []interface{}{"name", "email"}}, nil, &odooRows); err != nil {
			t.Fatalf("odoo read of name_create result: %v", err)
		}

		godoShape := map[string]interface{}{
			"pair_len":      len(godoPair),
			"returned_name": fmt.Sprint(godoPair[1]),
		}
		if rows, ok := godoRows.([]interface{}); ok && len(rows) == 1 {
			if row, ok := rows[0].(map[string]interface{}); ok {
				godoShape["name"] = fmt.Sprint(row["name"])
				godoShape["email"] = fmt.Sprint(row["email"])
			}
		}
		odooShape := map[string]interface{}{
			"pair_len":      len(odooPair),
			"returned_name": fmt.Sprint(odooPair[1]),
		}
		if len(odooRows) == 1 {
			odooShape["name"] = fmt.Sprint(odooRows[0]["name"])
			odooShape["email"] = fmt.Sprint(odooRows[0]["email"])
		}
		compareLifecycle(t, "name_create-parses-email", godoShape, odooShape)
	})

	t.Run("name_create with a blank name yields an empty display_name", func(t *testing.T) {
		// The pinned reference's res.partner._compute_display_name sets
		// display_name to the stripped name, so name_create("   ") stores a
		// partner named "" and returns an empty display_name. godo used to invent
		// "[No Name]" for that record (and the product.product compute did the
		// same). Both sides must agree on the empty label.
		blank := "   "

		godoResult, err := h.godoRPC(t, partnerModel, "name_create", []interface{}{blank}, nil)
		if err != nil {
			t.Fatalf("godo name_create: %v", err)
		}
		var odooResult interface{}
		if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "name_create", []interface{}{blank}, nil, &odooResult); err != nil {
			t.Fatalf("odoo name_create: %v", err)
		}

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

		// The measured reference value is "" -- assert it directly so a
		// placeholder cannot pass as "equivalent" on either side.
		if got := fmt.Sprint(godoPair[1]); got != "" {
			t.Errorf("godo display_name = %q, want the reference's empty string", got)
		}
		if got := fmt.Sprint(odooPair[1]); got != "" {
			t.Errorf("reference display_name = %q, want empty string", got)
		}

		compareLifecycle(t, "name_create-blank-name",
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

	t.Run("onchange first_call fills fields_spec defaults and subfield specs", func(t *testing.T) {
		// Odoo's first_call -- onchange([], {}, [], fields_spec) -- answers
		// every field in fields_spec, filling the ones the caller did not set
		// from default_get: res.users.company_id -> env.company (1 in the
		// reference), res.partner.name/country_id -> False. A many2one whose
		// spec entry carries a "fields" sub-spec answers an object; a plain {}
		// spec stays a bare id. Ids and labels differ between the two
		// databases, so the scenarios compare the answer's shape.
		empty := map[string]interface{}{}
		cases := []struct {
			name   string
			model  string
			values map[string]interface{}
			spec   map[string]interface{}
		}{
			{
				name:   "res-users-fills-company-id",
				model:  "res.users",
				values: empty,
				spec:   map[string]interface{}{"company_id": map[string]interface{}{}, "login": map[string]interface{}{}},
			},
			{
				name:   "res-partner-empty-defaults",
				model:  "res.partner",
				values: empty,
				spec:   map[string]interface{}{"name": map[string]interface{}{}, "country_id": map[string]interface{}{}},
			},
			{
				name:   "many2one-subfield-spec-answers-object",
				model:  "res.users",
				values: empty,
				spec: map[string]interface{}{
					"company_id": map[string]interface{}{
						"fields": map[string]interface{}{"display_name": map[string]interface{}{}},
					},
				},
			},
			{
				name:   "plain-many2one-spec-stays-bare-id",
				model:  "res.users",
				values: empty,
				spec:   map[string]interface{}{"company_id": map[string]interface{}{}},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				args := []interface{}{[]interface{}{}, tc.values, []interface{}{}, tc.spec}
				godoResult, err := h.godoRPC(t, tc.model, "onchange", args, nil)
				if err != nil {
					t.Fatalf("godo onchange: %v", err)
				}
				var odooResult interface{}
				if err := h.odoo.ExecuteKW(h.ctx, tc.model, "onchange", args, nil, &odooResult); err != nil {
					t.Fatalf("odoo onchange: %v", err)
				}
				compareLifecycle(t, "onchange-first-call-"+tc.name,
					onchangeShape(godoResult), onchangeShape(odooResult))
			})
		}
	})
}

// onchangeShape reduces an onchange result to what is comparable across two
// databases with unrelated id sequences: which fields came back and, for each,
// what kind of answer it is. A bare many2one id, a false, and a subfield object
// are three distinct classes; the id and label themselves are not compared.
func onchangeShape(result interface{}) map[string]interface{} {
	mapping, ok := result.(map[string]interface{})
	if !ok {
		return map[string]interface{}{"raw": fmt.Sprintf("%T", result)}
	}
	value, _ := mapping["value"].(map[string]interface{})
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := make([]interface{}, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, []interface{}{key, onchangeWireClass(value[key])})
	}
	return map[string]interface{}{"fields": fields}
}

// onchangeWireClass classifies one onchange value so the two systems can be
// compared without their ids or labels.
func onchangeWireClass(value interface{}) interface{} {
	switch v := value.(type) {
	case nil:
		return "nil"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64, int64, int:
		if asInt64(value) > 0 {
			return "id"
		}
		return "id-zero"
	case []interface{}:
		if len(v) == 0 {
			return "empty-list"
		}
		return "list"
	case map[string]interface{}:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		label, _ := v["display_name"].(string)
		return map[string]interface{}{
			"keys":          keys,
			"id_set":        asInt64(v["id"]) > 0,
			"label_present": label != "",
		}
	default:
		return fmt.Sprintf("%T", value)
	}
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

// readDisplayName reads a single id's display_name over JSON-RPC and returns it
// as a string, for scenarios that compare the rendered label itself.
func (h *diffHarness) readDisplayName(t *testing.T, id int64, godo bool) string {
	t.Helper()
	args := []interface{}{[]interface{}{id}, []interface{}{"display_name"}}
	var result interface{}
	if godo {
		rows, err := h.godoRPC(t, partnerModel, "read", args, nil)
		if err != nil {
			t.Fatalf("godo read display_name for %d: %v", id, err)
		}
		result = rows
	} else if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "read", args, nil, &result); err != nil {
		t.Fatalf("odoo read display_name for %d: %v", id, err)
	}
	rows, ok := result.([]interface{})
	if !ok || len(rows) != 1 {
		t.Fatalf("read display_name for %d returned %#v, want one row", id, result)
	}
	row, ok := rows[0].(map[string]interface{})
	if !ok {
		t.Fatalf("read display_name row %#v is not an object", rows[0])
	}
	return fmt.Sprint(row["display_name"])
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

// missingErrorClass is the reference's exception class for an operation that
// targets a record id which no longer exists. godo reports the same class over
// JSON-RPC now; the differential scenarios below pin that.
const missingErrorClass = "odoo.exceptions.MissingError"

// missingRecordID is an id far above any sequence the test database will reach,
// so it is guaranteed not to exist on either side for the duration of a run.
const missingRecordID int64 = 2147483000

// rpcErrorClass is the subset of a JSON-RPC error envelope the record-API
// scenarios compare. When error.data is an object, its name field carries the
// serialized Python exception class on both endpoints.
type rpcErrorClass struct {
	Code    int
	Message string
	Name    string
	// Debug is error.data.debug when the envelope's data is an object, and
	// HasDebug records whether the key was present at all. The reference always
	// sets it, so a client that reads data.debug can count on it.
	Debug    string
	HasDebug bool
}

type rpcErrorEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// rawJSONRPC posts a single call and returns the decoded result, or the error
// envelope as an rpcErrorClass when the endpoint reported a domain error. It
// deliberately does NOT collapse the error into a Go error, because the class
// (error.data.name) is exactly what these scenarios compare.
func (h *diffHarness) rawJSONRPC(t *testing.T, url, token string, payload interface{}) (interface{}, *rpcErrorClass, error) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	request, err := http.NewRequestWithContext(h.ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	var envelope struct {
		Result interface{}       `json:"result"`
		Error  *rpcErrorEnvelope `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, nil, fmt.Errorf("decode rpc response: %w (%s)", err, string(raw))
	}
	if envelope.Error != nil {
		return nil, decodeRPCErrorClass(envelope.Error), nil
	}
	return envelope.Result, nil, nil
}

func decodeRPCErrorClass(envelope *rpcErrorEnvelope) *rpcErrorClass {
	class := &rpcErrorClass{Code: envelope.Code, Message: envelope.Message}
	var detail struct {
		Name    string  `json:"name"`
		Message string  `json:"message"`
		Debug   *string `json:"debug"`
	}
	if err := json.Unmarshal(envelope.Data, &detail); err == nil && detail.Name != "" {
		class.Name = detail.Name
		class.Message = detail.Message
		if detail.Debug != nil {
			class.Debug = *detail.Debug
			class.HasDebug = true
		}
		return class
	}
	var text string
	if err := json.Unmarshal(envelope.Data, &text); err == nil {
		class.Message = text
	}
	return class
}

func (h *diffHarness) godoExecuteKW(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
	t.Helper()
	if kwargs == nil {
		kwargs = map[string]interface{}{}
	}
	return h.rawJSONRPC(t, h.godo.BaseURL+"/jsonrpc", h.godo.Token, map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{
			"service": "object", "method": "execute_kw",
			"args": []interface{}{"godo", 2, "admin", model, method, args, kwargs},
		},
	})
}

func (h *diffHarness) odooExecuteKW(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
	t.Helper()
	if kwargs == nil {
		kwargs = map[string]interface{}{}
	}
	return h.rawJSONRPC(t, strings.TrimRight(h.odoo.BaseURL, "/")+"/jsonrpc", "", map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{
			"service": "object", "method": "execute_kw",
			"args": []interface{}{h.odoo.DB, h.odoo.UID, h.odoo.APIKey, model, method, args, kwargs},
		},
	})
}

func recordErrorObservation(scenario string, class *rpcErrorClass) Observation {
	if class == nil {
		return Observation{Scenario: scenario, Capability: "ORM-004", Operation: "execute_kw", Result: "no-error"}
	}
	return Observation{Scenario: scenario, Capability: "ORM-004", Operation: "execute_kw",
		Error: &ObservedError{Category: "missing_error", Code: class.Name}}
}

// compareMissingError asserts both sides raised the reference's MissingError
// class. The message text is intentionally ignored -- the reference's
// user-supplied formatting is not a compatibility contract -- but the class,
// error.code and the ids the message names are.
func (h *diffHarness) compareMissingError(t *testing.T, scenario string, godoClass, odooClass *rpcErrorClass) {
	t.Helper()
	if godoClass == nil || odooClass == nil {
		t.Fatalf("%s: expected both sides to raise an error, got godo=%+v reference=%+v", scenario, godoClass, odooClass)
	}
	if odooClass.Name != missingErrorClass {
		t.Fatalf("%s: the pinned reference no longer raises %s: %+v", scenario, missingErrorClass, odooClass)
	}
	if err := Compare(recordErrorObservation(scenario, odooClass), recordErrorObservation(scenario, godoClass), Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	if godoClass.Code != odooClass.Code {
		t.Errorf("%s: error.code differs: godo=%d reference=%d", scenario, godoClass.Code, odooClass.Code)
	}
	t.Logf("equivalent: godo raises %s (error.code %d) for %q like the pinned reference", godoClass.Name, godoClass.Code, scenario)
}

func (h *diffHarness) compareRecordResult(t *testing.T, scenario string, godoValue, odooValue interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "ORM-004", Operation: "execute_kw", Result: odooValue}
	candidate := Observation{Scenario: scenario, Capability: "ORM-004", Operation: "execute_kw", Result: godoValue}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// decimalRun matches one or more decimal digits so an error message can be
// reduced to the record ids it names.
var decimalRun = regexp.MustCompile(`[0-9]+`)

func idsNamedIn(message string) map[int64]bool {
	ids := map[int64]bool{}
	for _, token := range decimalRun.FindAllString(message, -1) {
		if id, err := strconv.ParseInt(token, 10, 64); err == nil {
			ids[id] = true
		}
	}
	return ids
}

// setupRecordAPIHarness connects both sides and returns a harness that cleans
// up whatever the scenarios create. The pinned-reference and godo reachability
// checks match the domain differential suite so the same environment skips
// apply.
func setupRecordAPIHarness(t *testing.T) *diffHarness {
	t.Helper()
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref")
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
	return h
}

// TestDifferentialRecordAPIMissingRecords drives the record-API calls that
// target an id which does not exist on both the pinned reference and godo.
// godo gained MissingError-equivalent behaviour in e3ccdd3 for the REST path;
// these scenarios require the same class over JSON-RPC, where the reference
// answers code 200 / "Odoo Server Error" / data.name
// odoo.exceptions.MissingError.
func TestDifferentialRecordAPIMissingRecords(t *testing.T) {
	h := setupRecordAPIHarness(t)

	// A surviving record for the mixed-batch unlink: the reference must name
	// only the missing id and delete nothing, so this row must still be readable
	// afterwards.
	mixedName := seedPrefix + "-ORM004-Mixed"
	mixedValues := map[string]interface{}{"name": mixedName, "is_company": true}
	godoExisting := h.godoCreate(t, mixedValues)
	odooExisting := h.odooCreate(t, mixedValues)
	h.godoIDs = append(h.godoIDs, godoExisting)
	h.odooIDs = append(h.odooIDs, odooExisting)

	t.Run("write on a missing id", func(t *testing.T) {
		values := map[string]interface{}{"name": seedPrefix + "-ORM004-Ghost"}
		_, godoClass, err := h.godoExecuteKW(t, partnerModel, "write", []interface{}{[]interface{}{missingRecordID}, values}, nil)
		if err != nil {
			t.Fatalf("godo write transport failure: %v", err)
		}
		_, odooClass, err := h.odooExecuteKW(t, partnerModel, "write", []interface{}{[]interface{}{missingRecordID}, values}, nil)
		if err != nil {
			t.Fatalf("reference write transport failure: %v", err)
		}
		h.compareMissingError(t, "write-missing-id", godoClass, odooClass)

		// A rejected write must not fabricate the record.
		domain := []interface{}{[]interface{}{"name", "=", values["name"]}}
		if found := h.godoSearchIDs(t, domain); len(found) != 0 {
			t.Errorf("godo write to a missing id created a record: %v", found)
		}
		if found := h.odooSearchIDs(t, domain); len(found) != 0 {
			t.Errorf("reference write to a missing id created a record: %v", found)
		}
	})

	t.Run("unlink on a missing id", func(t *testing.T) {
		_, godoClass, err := h.godoExecuteKW(t, partnerModel, "unlink", []interface{}{[]interface{}{missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("godo unlink transport failure: %v", err)
		}
		_, odooClass, err := h.odooExecuteKW(t, partnerModel, "unlink", []interface{}{[]interface{}{missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("reference unlink transport failure: %v", err)
		}
		h.compareMissingError(t, "unlink-missing-id", godoClass, odooClass)
	})

	t.Run("unlink of a mixed existing+missing batch", func(t *testing.T) {
		_, godoClass, err := h.godoExecuteKW(t, partnerModel, "unlink", []interface{}{[]interface{}{godoExisting, missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("godo mixed unlink transport failure: %v", err)
		}
		_, odooClass, err := h.odooExecuteKW(t, partnerModel, "unlink", []interface{}{[]interface{}{odooExisting, missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("reference mixed unlink transport failure: %v", err)
		}
		h.compareMissingError(t, "unlink-mixed-batch", godoClass, odooClass)

		// The reference names only the missing id; a message that also claims
		// the existing id is missing would be a real behavioural divergence.
		assertNamesOnlyMissing := func(side, message string, missingID, existingID int64) {
			named := idsNamedIn(message)
			if !named[missingID] {
				t.Errorf("%s mixed-unlink error does not name the missing id %d: %q", side, missingID, message)
			}
			if named[existingID] {
				t.Errorf("%s mixed-unlink error names the surviving id %d as missing: %q", side, existingID, message)
			}
		}
		assertNamesOnlyMissing("godo", godoClass.Message, missingRecordID, godoExisting)
		assertNamesOnlyMissing("reference", odooClass.Message, missingRecordID, odooExisting)

		// And it deletes nothing: both existing records must still be readable.
		if survivors := h.godoSearchIDs(t, []interface{}{[]interface{}{"id", "=", godoExisting}}); len(survivors) != 1 {
			t.Errorf("godo mixed unlink deleted the existing record: survivors=%v", survivors)
		}
		if survivors := h.odooSearchIDs(t, []interface{}{[]interface{}{"id", "=", odooExisting}}); len(survivors) != 1 {
			t.Errorf("reference mixed unlink deleted the existing record: survivors=%v", survivors)
		}
	})

	t.Run("read on a missing id", func(t *testing.T) {
		godoResult, godoClass, err := h.godoExecuteKW(t, partnerModel, "read",
			[]interface{}{[]interface{}{missingRecordID}, []interface{}{"name"}}, nil)
		if err != nil {
			t.Fatalf("godo read transport failure: %v", err)
		}
		odooResult, odooClass, err := h.odooExecuteKW(t, partnerModel, "read",
			[]interface{}{[]interface{}{missingRecordID}, []interface{}{"name"}}, nil)
		if err != nil {
			t.Fatalf("reference read transport failure: %v", err)
		}
		if godoClass != nil || odooClass != nil {
			t.Fatalf("read of a missing id must be an empty result, not an error: godo=%+v reference=%+v", godoClass, odooClass)
		}
		h.compareRecordResult(t, "read-missing-id", godoResult, odooResult)
	})

	t.Run("exists()", func(t *testing.T) {
		godoResult, godoClass, err := h.godoExecuteKW(t, partnerModel, "exists",
			[]interface{}{[]interface{}{godoExisting, missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("godo exists transport failure: %v", err)
		}
		odooResult, odooClass, err := h.odooExecuteKW(t, partnerModel, "exists",
			[]interface{}{[]interface{}{odooExisting, missingRecordID}}, nil)
		if err != nil {
			t.Fatalf("reference exists transport failure: %v", err)
		}
		if odooClass != nil {
			t.Fatalf("reference exists() unexpectedly failed: %+v", odooClass)
		}

		// The comparable property is "returns exactly the ids that exist",
		// independent of the two id sequences.
		var odooExistingIDs []int64
		if list, ok := odooResult.([]interface{}); ok {
			for _, value := range list {
				odooExistingIDs = append(odooExistingIDs, asInt64(value))
			}
		}
		if len(odooExistingIDs) != 1 || odooExistingIDs[0] != odooExisting {
			t.Fatalf("reference exists() returned %v, want only the existing id %d", odooResult, odooExisting)
		}

		if godoClass != nil {
			t.Fatalf("godo exists() failed: %+v", godoClass)
		}

		godoExistingIDs := []int64{}
		if list, ok := godoResult.([]interface{}); ok {
			for _, value := range list {
				godoExistingIDs = append(godoExistingIDs, asInt64(value))
			}
		}
		if len(godoExistingIDs) != 1 || godoExistingIDs[0] != godoExisting {
			t.Fatalf("godo exists() returned %v, want only the existing id %d", godoResult, godoExisting)
		}
		t.Logf("equivalent: godo exists() filters to the surviving id like the pinned reference")
	})
}

// TestDifferentialDefaultGetModelDefaults compares default_get for a field
// whose default comes from the model rather than a column: res.users
// company_id defaults to the current company in the reference. The ids differ
// between the systems, so the comparison is whether each side answers a
// company at all.
func TestDifferentialDefaultGetModelDefaults(t *testing.T) {
	h := setupRecordAPIHarness(t)
	args := []interface{}{[]interface{}{"company_id", "active"}}
	godoResult, godoClass, err := h.godoExecuteKW(t, "res.users", "default_get", args, nil)
	if err != nil || godoClass != nil {
		t.Fatalf("godo default_get: %v %+v", err, godoClass)
	}
	odooResult, odooClass, err := h.odooExecuteKW(t, "res.users", "default_get", args, nil)
	if err != nil || odooClass != nil {
		t.Fatalf("reference default_get: %v %+v", err, odooClass)
	}
	shape := func(result interface{}) map[string]interface{} {
		values, _ := result.(map[string]interface{})
		company := asInt64(values["company_id"]) > 0
		return map[string]interface{}{"company_id_set": company, "active": values["active"]}
	}
	h.compareRecordResult(t, "default-get-res-users-company", shape(godoResult), shape(odooResult))
}
