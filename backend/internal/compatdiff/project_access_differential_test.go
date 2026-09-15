package compatdiff

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Differential check for APP-PROJ-001 access: what a non-manager internal
// project user (project.group_project_user, not a project manager) may read,
// create and write on project.project and project.task.
//
// The pinned Odoo 18 reference declares the project-user ACL with
// project.project perm_read=1 and perm_write=0 (create/unlink=0), while
// project.task is read/write/create/unlink=1. godo's project module shipped the
// same ACL with project.project perm_write=1, so a project user could rename a
// project they could see; the reference refuses that with AccessError. This
// test exercises the same project user on both systems against a project the
// user can see (privacy_visibility=employees on both systems) and compares
// allowed/refused together with the error class.
//
// Odoo's followers-only project visibility is enforced by record rules whose
// domains read the non-stored message_partner_ids field (searched through
// mail.followers) against user.partner_id. godo now has the privacy_visibility
// field (migration 000008) and does apply record rules on read/search, but it
// cannot express "the user's partner follows this record": the registry has no
// searchable/computed-search field backed by mail.followers, and project.project
// is not a mail.thread model, so it has no followers and no message_subscribe.
// The followers-only case is therefore recorded as a known divergence instead
// of being asserted equal. The field definition itself -- values, labels,
// required and default -- is read from the pinned reference's
// fields_get/default_get and compared against godo's.
//
// The project module lives in the reference database named by
// ODOO_REFERENCE_APPS_DB (default godo_ref_apps), not the default
// ODOO_REFERENCE_DB (godo_ref), so the test skips with a clear message when
// that database lacks project.project rather than reporting a false divergence.
const projectAccessPrefix = "ZQ7ProjAcc"

// accessErrorClass is the exception class both systems raise when ir.model.access
// or the record rules refuse an operation.
const accessErrorClass = "odoo.exceptions.AccessError"

// accessCall is one side's JSON-RPC transport bound to the project-user
// identity. Both systems return an error class rather than a transport error
// when the operation is refused.
type accessCall func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)

type accessOutcome struct {
	allowed bool
	class   *rpcErrorClass
}

func accessClassString(class *rpcErrorClass) string {
	if class == nil {
		return "none"
	}
	if class.Name != "" {
		return class.Name
	}
	return class.Message
}

// asMapList decodes a JSON-RPC list result without failing the test, so it can
// also be used from t.Cleanup.
func asMapList(value interface{}) []map[string]interface{} {
	list, ok := value.([]interface{})
	if !ok {
		return nil
	}
	rows := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		if row, ok := item.(map[string]interface{}); ok {
			rows = append(rows, row)
		}
	}
	return rows
}

func relationID(value interface{}) (int64, bool) {
	rel, ok := value.([]interface{})
	if !ok || len(rel) != 2 {
		return 0, false
	}
	return asInt64(rel[0]), true
}

func int64IDs(ids []int64) []interface{} {
	out := make([]interface{}, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func emptyIfNil(kwargs map[string]interface{}) map[string]interface{} {
	if kwargs == nil {
		return map[string]interface{}{}
	}
	return kwargs
}

func toInt64Slice(value interface{}) []int64 {
	list, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		ids = append(ids, asInt64(item))
	}
	return ids
}

// rawModelCall sends one execute_kw and returns the result or the JSON-RPC
// error class. Both sides use the standard Odoo transport argument shape; the
// credential slots are ignored by godo, where the bearer token is the identity.
func (h *diffHarness) rawModelCall(t *testing.T, url, token string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	result, class, err := h.rawJSONRPC(t, url, token, map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{
			"service": "object", "method": "execute_kw",
			"args": args,
		},
	})
	if err != nil {
		t.Fatalf("model call to %s transport failure: %v", url, err)
	}
	return result, class
}

func exerciseProjectAccess(t *testing.T, side string, call accessCall, model, method string, args []interface{}, kwargs map[string]interface{}) accessOutcome {
	t.Helper()
	_, class := call(t, model, method, args, kwargs)
	outcome := accessOutcome{allowed: class == nil, class: class}
	t.Logf("%s: %s.%s -> allowed=%v (class %s)", side, model, method, outcome.allowed, accessClassString(class))
	return outcome
}

// compareProjectAccess pins the reference outcome (so a change in the pinned
// database is reported as reference drift, not silently accepted) and requires
// godo to agree, including the exception class when the operation is refused.
func compareProjectAccess(t *testing.T, label string, godo, reference accessOutcome, wantAllowed bool) {
	t.Helper()
	if reference.allowed != wantAllowed {
		t.Errorf("%s: pinned reference outcome changed: allowed=%v, want %v (class %s)",
			label, reference.allowed, wantAllowed, accessClassString(reference.class))
	}
	if godo.allowed != reference.allowed {
		t.Errorf("%s: access diverges: godo allowed=%v (class %s) reference allowed=%v (class %s)",
			label, godo.allowed, accessClassString(godo.class), reference.allowed, accessClassString(reference.class))
		return
	}
	if !godo.allowed {
		if reference.class == nil || reference.class.Name != accessErrorClass {
			t.Errorf("%s: reference refused with class %s, want %s", label, accessClassString(reference.class), accessErrorClass)
			return
		}
		if godo.class == nil || godo.class.Name != accessErrorClass {
			t.Errorf("%s: godo refused with class %s, want %s like the reference", label, accessClassString(godo.class), accessErrorClass)
			return
		}
	}
	t.Logf("equivalent: %s allowed=%v on both systems", label, godo.allowed)
}

func TestProjectAccessDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping project access differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the project module installed", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "project.project", "fields_get",
		[]interface{}{[]interface{}{"name"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no project.project model (%v); "+
			"set ODOO_REFERENCE_APPS_DB to a database with the project module installed", refDB, err)
	}

	// Admin transports. The user transports are built after the user is created.
	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", 2, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	unlinkIDs := func(t *testing.T, call accessCall, model string, ids []int64) {
		var positive []int64
		for _, id := range ids {
			if id > 0 {
				positive = append(positive, id)
			}
		}
		if len(positive) == 0 {
			return
		}
		call(t, model, "unlink", []interface{}{int64IDs(positive)}, nil)
	}
	partnerIDsOf := func(call accessCall, userID int64) []int64 {
		if userID == 0 {
			return nil
		}
		result, class := call(t, "res.users", "read", []interface{}{[]interface{}{userID}, []interface{}{"partner_id"}}, nil)
		if class != nil {
			return nil
		}
		var partners []int64
		for _, row := range asMapList(result) {
			if id, ok := relationID(row["partner_id"]); ok && id != 0 {
				partners = append(partners, id)
			}
		}
		return partners
	}

	// Remove any ZQ7ProjAcc leftovers from an interrupted earlier run before
	// seeding, so a crash cannot make the next run ambiguous. Tasks are removed
	// before their projects, and users before their partners.
	for _, call := range []accessCall{godoAdminCall, odooAdminCall} {
		for _, model := range []string{"project.task", "project.project"} {
			result, class := call(t, model, "search",
				[]interface{}{[]interface{}{[]interface{}{"name", "ilike", projectAccessPrefix}}}, nil)
			if class != nil {
				continue
			}
			unlinkIDs(t, call, model, toInt64Slice(result))
		}
		result, class := call(t, "res.users", "search",
			[]interface{}{[]interface{}{[]interface{}{"login", "ilike", projectAccessPrefix}}}, nil)
		if class != nil {
			continue
		}
		users := toInt64Slice(result)
		var partners []int64
		for _, userID := range users {
			partners = append(partners, partnerIDsOf(call, userID)...)
		}
		unlinkIDs(t, call, "res.users", users)
		unlinkIDs(t, call, "res.partner", partners)
	}

	// Resolve the project-user group on each side. godo's JSON-RPC surface does
	// not expose ir.model.data, so its group is read from the ACL row itself.
	godoACL, class := godoAdminCall(t, "ir.model.access", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"name", "=", "project.project user"}}},
		map[string]interface{}{"fields": []interface{}{"group_id"}})
	if class != nil {
		t.Fatalf("godo ir.model.access search_read failed: %s %s", class.Name, class.Message)
	}
	godoACLRows := asMapList(godoACL)
	if len(godoACLRows) != 1 {
		t.Fatalf("godo project.project user ACL rows = %d, want 1", len(godoACLRows))
	}
	godoGroupID, ok := relationID(godoACLRows[0]["group_id"])
	if !ok || godoGroupID == 0 {
		t.Fatalf("godo project.project user ACL has no group_id: %v", godoACLRows[0]["group_id"])
	}

	odooGroup, class := odooAdminCall(t, "ir.model.data", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"module", "=", "project"}, []interface{}{"name", "=", "group_project_user"}}},
		map[string]interface{}{"fields": []interface{}{"res_id"}})
	if class != nil {
		t.Fatalf("reference ir.model.data search_read failed: %s %s", class.Name, class.Message)
	}
	odooGroupRows := asMapList(odooGroup)
	if len(odooGroupRows) != 1 {
		t.Fatalf("reference group_project_user ir.model.data rows = %d, want 1", len(odooGroupRows))
	}
	odooGroupID := asInt64(odooGroupRows[0]["res_id"])
	if odooGroupID == 0 {
		t.Fatalf("reference group_project_user res_id is zero: %v", odooGroupRows[0])
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	login := projectAccessPrefix + "." + suffix + "@example.test"
	const password = "ZQ7-Probe-pass-1"
	projectName := projectAccessPrefix + " Project " + suffix
	taskName := projectAccessPrefix + " Task " + suffix
	followersProjectName := projectAccessPrefix + " Followers " + suffix
	followersTaskName := projectAccessPrefix + " Followers Task " + suffix

	var (
		gUserID, oUserID             int64
		gProj, oProj, gFProj, oFProj int64
		gTask, oTask, gFTask, oFTask int64
		gCreatedTask, oCreatedTask   int64
		gTaskIDs, oTaskIDs           []int64
		gProjectIDs, oProjectIDs     []int64
	)

	createAs := func(t *testing.T, call accessCall, model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := call(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s.create %v refused by admin: %s %s", model, values, class.Name, class.Message)
		}
		return firstID(result)
	}

	gUserID = createAs(t, godoAdminCall, "res.users", map[string]interface{}{
		"name": projectAccessPrefix + " User", "login": login, "password": password, "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{godoGroupID}}},
	})
	oUserID = createAs(t, odooAdminCall, "res.users", map[string]interface{}{
		"name": projectAccessPrefix + " User", "login": login, "password": password, "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{odooGroupID}}},
	})

	t.Cleanup(func() {
		// The test context is canceled by the time cleanups run, so use a fresh
		// one. Tasks go before their projects; users go before their partners.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx

		gPartners := partnerIDsOf(godoAdminCall, gUserID)
		oPartners := partnerIDsOf(odooAdminCall, oUserID)

		for _, id := range gTaskIDs {
			h.godoDeleteModel(t, "project.task", id)
		}
		for _, id := range oTaskIDs {
			h.odooUnlinkModel(t, "project.task", id)
		}
		for _, id := range gProjectIDs {
			h.godoDeleteModel(t, "project.project", id)
		}
		for _, id := range oProjectIDs {
			h.odooUnlinkModel(t, "project.project", id)
		}
		unlinkIDs(t, godoAdminCall, "res.users", []int64{gUserID})
		unlinkIDs(t, odooAdminCall, "res.users", []int64{oUserID})
		unlinkIDs(t, godoAdminCall, "res.partner", gPartners)
		unlinkIDs(t, odooAdminCall, "res.partner", oPartners)
	})

	// The project is employees-visible on both systems: every internal user may
	// read it, which is the base case for this ACL check.
	gProj = createAs(t, godoAdminCall, "project.project", map[string]interface{}{
		"name": projectName, "privacy_visibility": "employees",
	})
	oProj = createAs(t, odooAdminCall, "project.project", map[string]interface{}{
		"name": projectName, "privacy_visibility": "employees",
	})
	gProjectIDs = append(gProjectIDs, gProj)
	oProjectIDs = append(oProjectIDs, oProj)

	gTask = createAs(t, godoAdminCall, "project.task", map[string]interface{}{"name": taskName, "project_id": gProj})
	oTask = createAs(t, odooAdminCall, "project.task", map[string]interface{}{"name": taskName, "project_id": oProj})
	gTaskIDs = append(gTaskIDs, gTask)
	oTaskIDs = append(oTaskIDs, oTask)

	// The followers-only project documents the still-unenforced visibility gap:
	// both sides now store privacy_visibility=followers, but only the reference
	// applies it to reads. Its task has no explicit visibility; it inherits the
	// project's.
	gFProj = createAs(t, godoAdminCall, "project.project", map[string]interface{}{
		"name": followersProjectName, "privacy_visibility": "followers",
	})
	oFProj = createAs(t, odooAdminCall, "project.project", map[string]interface{}{
		"name": followersProjectName, "privacy_visibility": "followers",
	})
	gProjectIDs = append(gProjectIDs, gFProj)
	oProjectIDs = append(oProjectIDs, oFProj)

	gFTask = createAs(t, godoAdminCall, "project.task", map[string]interface{}{"name": followersTaskName, "project_id": gFProj})
	oFTask = createAs(t, odooAdminCall, "project.task", map[string]interface{}{"name": followersTaskName, "project_id": oFProj})
	gTaskIDs = append(gTaskIDs, gFTask)
	oTaskIDs = append(oTaskIDs, oFTask)

	// Log in as the project user on both systems and bind the transports to it.
	godoUserAdapter := &GodoAdapter{BaseURL: godoURL}
	if _, err := godoUserAdapter.Login(ctx, login, password); err != nil {
		t.Fatalf("godo login as project user %q failed: %v", login, err)
	}
	odooUserAdapter := &OdooAdapter{BaseURL: refURL, DB: refDB}
	odooUserUID, err := odooUserAdapter.Authenticate(ctx, login, password)
	if err != nil {
		t.Fatalf("reference login as project user %q failed: %v", login, err)
	}

	godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", godoUserAdapter.Token,
			[]interface{}{"godo", 2, "session", model, method, args, emptyIfNil(kwargs)})
	})
	odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, odooUserUID, password, model, method, args, emptyIfNil(kwargs)})
	})

	projectReadArgs := func(id int64) []interface{} {
		return []interface{}{[]interface{}{id}, []interface{}{"name"}}
	}

	// APP-PROJ-001 step 1: read the reference's privacy_visibility definition
	// from fields_get/default_get rather than assuming it, then require godo's
	// newly added field to match value-for-value and default-for-default. Pinning
	// the reference values here turns a change in the shared pinned database into
	// a reported drift instead of a silent pass.
	t.Run("privacy_visibility definition matches reference", func(t *testing.T) {
		fieldDef := func(call accessCall, side string) map[string]interface{} {
			result, class := call(t, "project.project", "fields_get",
				[]interface{}{
					[]interface{}{"privacy_visibility"},
					[]interface{}{"type", "string", "required", "selection", "readonly", "store"},
				}, nil)
			if class != nil {
				t.Fatalf("%s project.project.fields_get(privacy_visibility) failed: %s %s", side, class.Name, class.Message)
			}
			all, ok := result.(map[string]interface{})
			if !ok {
				t.Fatalf("%s project.project.fields_get returned %T, want an object keyed by field name", side, result)
			}
			def, ok := all["privacy_visibility"].(map[string]interface{})
			if !ok {
				t.Fatalf("%s project.project has no privacy_visibility field: %v", side, all)
			}
			return def
		}
		selectionPairs := func(def map[string]interface{}) [][2]string {
			raw, ok := def["selection"].([]interface{})
			if !ok {
				return nil
			}
			pairs := make([][2]string, 0, len(raw))
			for _, item := range raw {
				pair, ok := item.([]interface{})
				if !ok || len(pair) != 2 {
					continue
				}
				value, _ := pair[0].(string)
				label, _ := pair[1].(string)
				pairs = append(pairs, [2]string{value, label})
			}
			return pairs
		}
		defaultOf := func(call accessCall, side string) interface{} {
			result, class := call(t, "project.project", "default_get",
				[]interface{}{[]interface{}{"privacy_visibility"}}, nil)
			if class != nil {
				t.Fatalf("%s project.project.default_get(privacy_visibility) failed: %s %s", side, class.Name, class.Message)
			}
			all, ok := result.(map[string]interface{})
			if !ok {
				return nil
			}
			return all["privacy_visibility"]
		}

		refField := fieldDef(odooAdminCall, "reference")
		godoField := fieldDef(godoAdminCall, "godo")

		// Pin the reference definition the test was written against.
		if refField["type"] != "selection" || refField["required"] != true {
			t.Errorf("pinned reference privacy_visibility changed: type=%v required=%v, want selection/true",
				refField["type"], refField["required"])
		}
		refSelection := selectionPairs(refField)
		if len(refSelection) == 0 {
			t.Fatalf("pinned reference privacy_visibility has no selection values: %v", refField)
		}
		godoSelection := selectionPairs(godoField)
		if !reflect.DeepEqual(godoSelection, refSelection) {
			t.Errorf("privacy_visibility selection diverges:\n godo      = %v\n reference = %v", godoSelection, refSelection)
		}
		for _, attr := range []string{"type", "string", "required", "readonly", "store"} {
			if godoField[attr] != refField[attr] {
				t.Errorf("privacy_visibility %s diverges: godo=%v reference=%v", attr, godoField[attr], refField[attr])
			}
		}
		refDefault := defaultOf(odooAdminCall, "reference")
		godoDefault := defaultOf(godoAdminCall, "godo")
		if refDefault != "portal" {
			t.Errorf("pinned reference privacy_visibility default changed: got %v, want portal", refDefault)
		}
		if !reflect.DeepEqual(godoDefault, refDefault) {
			t.Errorf("privacy_visibility default diverges: godo=%v reference=%v", godoDefault, refDefault)
		}
	})

	t.Run("project read", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.project", "read", projectReadArgs(gProj), nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.project", "read", projectReadArgs(oProj), nil)
		compareProjectAccess(t, "project read", g, o, true)
	})

	t.Run("project write refused", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.project", "write",
			[]interface{}{[]interface{}{gProj}, map[string]interface{}{"name": projectName + " W"}}, nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.project", "write",
			[]interface{}{[]interface{}{oProj}, map[string]interface{}{"name": projectName + " W"}}, nil)
		compareProjectAccess(t, "project write", g, o, false)
	})

	t.Run("project create refused", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.project", "create",
			[]interface{}{map[string]interface{}{"name": projectName + " New"}}, nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.project", "create",
			[]interface{}{map[string]interface{}{"name": projectName + " New"}}, nil)
		compareProjectAccess(t, "project create", g, o, false)
	})

	t.Run("task read", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.task", "read", projectReadArgs(gTask), nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.task", "read", projectReadArgs(oTask), nil)
		compareProjectAccess(t, "task read", g, o, true)
	})

	t.Run("task write", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.task", "write",
			[]interface{}{[]interface{}{gTask}, map[string]interface{}{"name": taskName + " W"}}, nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.task", "write",
			[]interface{}{[]interface{}{oTask}, map[string]interface{}{"name": taskName + " W"}}, nil)
		compareProjectAccess(t, "task write", g, o, true)
	})

	t.Run("task create", func(t *testing.T) {
		gResult, gClass := godoUserCall(t, "project.task", "create",
			[]interface{}{map[string]interface{}{"name": taskName + " New", "project_id": gProj}}, nil)
		oResult, oClass := odooUserCall(t, "project.task", "create",
			[]interface{}{map[string]interface{}{"name": taskName + " New", "project_id": oProj}}, nil)
		g := accessOutcome{allowed: gClass == nil, class: gClass}
		o := accessOutcome{allowed: oClass == nil, class: oClass}
		compareProjectAccess(t, "task create", g, o, true)
		if gClass == nil {
			gCreatedTask = firstID(gResult)
			gTaskIDs = append(gTaskIDs, gCreatedTask)
		}
		if oClass == nil {
			oCreatedTask = firstID(oResult)
			oTaskIDs = append(oTaskIDs, oCreatedTask)
		}
	})

	// Recorded divergence: followers-only visibility is enforced by record
	// rules whose domains search mail.followers through the non-stored
	// message_partner_ids field. godo now stores privacy_visibility and applies
	// record rules on read, but cannot express the follower predicate, so the
	// non-follower read cannot raise the reference's AccessError. Assert only
	// that the reference still hides the project and its task, then record the
	// gap.
	t.Run("followers-only project read (recorded divergence)", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.project", "read", projectReadArgs(gFProj), nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.project", "read", projectReadArgs(oFProj), nil)
		if o.allowed {
			t.Errorf("pinned reference no longer hides a followers-only project from a non-follower project user (class %s)",
				accessClassString(o.class))
			return
		}
		if g.allowed == o.allowed {
			t.Logf("equivalent: followers-only project read allowed=%v on both systems", g.allowed)
			return
		}
		t.Logf("recorded divergence: reference refuses read of a followers-only project to a non-follower project user (%s) while godo allows it; "+
			"godo stores privacy_visibility but has no searchable message_partner_ids backed by mail.followers, so its rule domains cannot express the follower predicate",
			accessClassString(o.class))
	})

	t.Run("followers-only task read (recorded divergence)", func(t *testing.T) {
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.task", "read", projectReadArgs(gFTask), nil)
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.task", "read", projectReadArgs(oFTask), nil)
		if o.allowed {
			t.Errorf("pinned reference no longer hides a task in a followers-only project from a non-follower project user (class %s)",
				accessClassString(o.class))
			return
		}
		if g.allowed == o.allowed {
			t.Logf("equivalent: followers-only task read allowed=%v on both systems", g.allowed)
			return
		}
		t.Logf("recorded divergence: reference refuses read of a task in a followers-only project to a non-follower project user (%s) while godo allows it; "+
			"godo cannot express project_id.message_partner_ids in a rule domain",
			accessClassString(o.class))
	})

	// The followers-only rule allows a project user once the user's own partner
	// follows the project (message_partner_ids contains user.partner_id). On the
	// pinned reference this subscribes the partner and the read then succeeds.
	// godo cannot reproduce either half: project.project is not a mail.thread
	// model, so message_subscribe is not even available on it, and without the
	// follower predicate godo allows the read before and after. Assert the
	// reference behavior strictly and record godo's capability gap instead of
	// failing on it.
	t.Run("followers-only read after the user's partner follows (recorded divergence)", func(t *testing.T) {
		gPartners := partnerIDsOf(godoAdminCall, gUserID)
		oPartners := partnerIDsOf(odooAdminCall, oUserID)
		if len(gPartners) == 0 || len(oPartners) == 0 {
			t.Fatalf("could not resolve the project user's partner (godo %v, reference %v)", gPartners, oPartners)
		}

		// Reference: subscribe the user's partner to the followers-only project
		// and its task; the read must then succeed.
		for _, target := range []struct {
			model string
			id    int64
		}{
			{"project.project", oFProj},
			{"project.task", oFTask},
		} {
			if _, class := odooAdminCall(t, target.model, "message_subscribe",
				[]interface{}{[]interface{}{target.id}},
				map[string]interface{}{"partner_ids": int64IDs(oPartners)}); class != nil {
				t.Fatalf("reference %s.message_subscribe failed: %s %s", target.model, class.Name, class.Message)
			}
		}
		o := exerciseProjectAccess(t, "reference", odooUserCall, "project.project", "read", projectReadArgs(oFProj), nil)
		if !o.allowed {
			t.Errorf("pinned reference still hides a followers-only project after the user's partner subscribed (class %s)",
				accessClassString(o.class))
			return
		}

		// godo: project.project is not a mail.thread model, so the record cannot
		// gain followers and message_subscribe is not available on it. Record the
		// capability gap; the read stays allowed because the follower predicate
		// cannot be expressed.
		if _, class := godoAdminCall(t, "project.project", "message_subscribe",
			[]interface{}{[]interface{}{gFProj}},
			map[string]interface{}{"partner_ids": int64IDs(gPartners)}); class != nil {
			t.Logf("recorded capability gap: godo project.project has no message_subscribe (%s); it is not a mail.thread model, so the record cannot gain followers",
				accessClassString(class))
		}
		g := exerciseProjectAccess(t, "godo", godoUserCall, "project.project", "read", projectReadArgs(gFProj), nil)
		if g.allowed == o.allowed {
			t.Logf("equivalent after partner subscribed: followers-only project read allowed=%v on both systems", g.allowed)
			return
		}
		t.Logf("recorded divergence: after the user's partner follows the project the reference allows read (allowed=%v) while godo read is allowed=%v; "+
			"godo has no searchable message_partner_ids and project.project has no followers", o.allowed, g.allowed)
	})
}
