package compatdiff

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialMultiCompanyIsolation builds the same two-company fixture on
// the pinned reference and on godo -- companies A and B, a user allowed only
// A, a partner in each company and one shared partner with no company -- and
// compares what that user can do. Before this suite godo hid the shared
// partner, answered a read of company B's partner with [] (or with only the
// permitted rows of a mixed batch) instead of AccessError, reported every
// company refusal in the generic -32000 envelope, and dropped "id" from every
// non-superuser read.
func TestDifferentialMultiCompanyIsolation(t *testing.T) {
	h := setupRecordAPIHarness(t)
	prefix := fmt.Sprintf("%s-SEC4-%d", seedPrefix, time.Now().UnixNano())
	login, password := strings.ToLower(prefix)+"-user", "Sec4-diff-pass"

	ref := newReferenceMultiCompanyFixture(t, h, prefix, login, password)
	godo := newGodoMultiCompanyFixture(t, h, prefix, login, password)

	nameDomain := []interface{}{[]interface{}{"name", "like", prefix + " P"}}
	nameFields := map[string]interface{}{"fields": []interface{}{"name"}}

	t.Run("search_read shows the own company's and the shared partner", func(t *testing.T) {
		godoRows, godoErr := godo.call(t, "search_read", []interface{}{nameDomain}, nameFields)
		refRows, refErr := ref.call(t, "search_read", []interface{}{nameDomain}, nameFields)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-search_read", sortedNames(godoRows), sortedNames(refRows))
		requireIDs(t, "godo search_read", godoRows)
	})

	t.Run("search_count agrees", func(t *testing.T) {
		godoCount, godoErr := godo.call(t, "search_count", []interface{}{nameDomain}, nil)
		refCount, refErr := ref.call(t, "search_count", []interface{}{nameDomain}, nil)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-search_count", godoCount, refCount)
	})

	t.Run("reading the shared partner is allowed", func(t *testing.T) {
		godoRows, godoErr := godo.call(t, "read", []interface{}{[]interface{}{godo.shared}}, nameFields)
		refRows, refErr := ref.call(t, "read", []interface{}{[]interface{}{ref.shared}}, nameFields)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-read-shared", sortedNames(godoRows), sortedNames(refRows))
		requireIDs(t, "godo read", godoRows)
	})

	refusals := []struct {
		scenario string
		method   string
		args     func(f *multiCompanyFixture) []interface{}
		kwargs   map[string]interface{}
	}{
		{"read-other-company", "read", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}}
		}, nameFields},
		{"read-own-and-other-company", "read", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerA, f.partnerB}}
		}, nameFields},
		{"create-in-other-company", "create", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{map[string]interface{}{"name": prefix + " PX", "company_id": f.companyB}}
		}, nil},
		{"write-other-company", "write", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}, map[string]interface{}{"name": prefix + " PB renamed"}}
		}, nil},
		{"unlink-other-company", "unlink", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}}
		}, nil},
	}
	for _, refusal := range refusals {
		t.Run(refusal.scenario, func(t *testing.T) {
			_, godoErr := godo.call(t, refusal.method, refusal.args(godo), refusal.kwargs)
			_, refErr := ref.call(t, refusal.method, refusal.args(ref), refusal.kwargs)
			if refErr == nil || refErr.Name != "odoo.exceptions.AccessError" {
				t.Fatalf("%s: the pinned reference no longer raises AccessError: %+v", refusal.scenario, refErr)
			}
			if godoErr == nil {
				t.Fatalf("%s: godo allowed what the reference refuses", refusal.scenario)
			}
			if godoErr.Name != refErr.Name || godoErr.Code != refErr.Code {
				t.Errorf("%s diverges: godo %s (code %d) vs reference %s (code %d)", refusal.scenario, godoErr.Name, godoErr.Code, refErr.Name, refErr.Code)
				return
			}
			t.Logf("equivalent: %s raises %s on both systems", refusal.scenario, godoErr.Name)
		})
	}

	// The refusals must not have changed anything.
	t.Run("company B's partner is untouched", func(t *testing.T) {
		for side, f := range map[string]*multiCompanyFixture{"godo": godo, "reference": ref} {
			rows, errClass := f.adminCall(t, "read", []interface{}{[]interface{}{f.partnerB}}, nameFields)
			if errClass != nil {
				t.Fatalf("%s admin read of company B's partner: %+v", side, errClass)
			}
			if names := sortedNames(rows); len(names) != 1 || names[0] != prefix+" PB" {
				t.Errorf("%s: company B's partner is now %v", side, names)
			}
		}
	})

	// SEC-004: Odoo scopes a read to every company named in the call context's
	// allowed_company_ids (defaulting to all of the user's companies), where
	// godo scopes to the one environment company. The two-company user makes
	// the difference observable. Cases: no context, [A], and [A, B].
	refA, refB := ref.companyA.(int64), ref.companyB.(int64)
	godoA, godoB := godo.companyA.(int64), godo.companyB.(int64)
	searchWithScope := func(t *testing.T, f *multiCompanyFixture, ids []int64) interface{} {
		t.Helper()
		kwargs := map[string]interface{}{"fields": []interface{}{"name"}}
		if ids != nil {
			kwargs["context"] = map[string]interface{}{"allowed_company_ids": ids}
		}
		rows, class := f.allowedCall(t, "search_read", []interface{}{nameDomain}, kwargs)
		if class != nil {
			t.Fatalf("search_read allowed_company_ids=%v: %+v", ids, class)
		}
		return rows
	}

	t.Run("SEC-004 allowed_company_ids absent: reference reads all allowed companies, godo one", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, nil)
		refRows := searchWithScope(t, ref, nil)
		if !namesEqual(refRows, prefix+" PA", prefix+" PB", prefix+" PS") {
			t.Fatalf("the pinned reference no longer defaults allowed_company_ids to both companies: %v", sortedNames(refRows))
		}
		if got := sortedNames(godoRows); !namesEqual(godoRows, prefix+" PA", prefix+" PS") {
			t.Fatalf("godo's default-company read changed: got %v, want [PA PS]", got)
		}
		t.Logf("KNOWN DIVERGENCE (recorded in SEC-004): reference reads %v across its allowed companies; godo reads %v for its one environment company", sortedNames(refRows), sortedNames(godoRows))
	})

	t.Run("SEC-004 allowed_company_ids [A] matches godo's default-company scope", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, []int64{godoA})
		refRows := searchWithScope(t, ref, []int64{refA})
		h.compareRecordResult(t, "allowed_company_ids-a", sortedNames(godoRows), sortedNames(refRows))
		if !namesEqual(refRows, prefix+" PA", prefix+" PS") {
			t.Fatalf("reference [A] read = %v", sortedNames(refRows))
		}
		t.Logf("equivalent: allowed_company_ids [A] yields %v on both systems", sortedNames(refRows))
	})

	t.Run("SEC-004 allowed_company_ids [A, B] matches godo's explicit multi-company scope", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, []int64{godoA, godoB})
		refRows := searchWithScope(t, ref, []int64{refA, refB})
		h.compareRecordResult(t, "allowed_company_ids-ab", sortedNames(godoRows), sortedNames(refRows))
		if !namesEqual(refRows, prefix+" PA", prefix+" PB", prefix+" PS") {
			t.Fatalf("reference [A, B] read = %v", sortedNames(refRows))
		}
		t.Logf("equivalent: allowed_company_ids [A, B] yields %v on both systems", sortedNames(refRows))
	})

	// KNOWN DIVERGENCE, pinned so a change on either side is noticed: the
	// reference lets the user move their own company's partner into a company
	// they are not a member of (res.partner's rule only checks the record as it
	// was), after which they can no longer see it. godo refuses the move --
	// "ORM writes reject assigning companies outside caller memberships" is a
	// deliberate SEC-004 guard, and the stricter behaviour is kept.
	t.Run("moving an own partner into the other company", func(t *testing.T) {
		move := func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerA}, map[string]interface{}{"company_id": f.companyB}}
		}
		refResult, refErr := ref.call(t, "write", move(ref), nil)
		if refErr != nil || refResult != true {
			t.Fatalf("the pinned reference no longer allows the move: %v %+v", refResult, refErr)
		}
		_, godoErr := godo.call(t, "write", move(godo), nil)
		if godoErr == nil || godoErr.Name != "odoo.exceptions.AccessError" {
			t.Fatalf("godo no longer refuses the move with AccessError: %+v", godoErr)
		}
		t.Logf("known divergence: the reference moves the partner, godo refuses with %s", godoErr.Name)
	})
}

// multiCompanyFixture is one side's two-company world and the restricted
// user's JSON-RPC session on it.
type multiCompanyFixture struct {
	companyA, companyB         any
	partnerA, partnerB, shared any
	call                       func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
	adminCall                  func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
	// allowedCall is a second restricted user whose memberships are both
	// company A and company B, with A as the default company. It exercises
	// SEC-004's allowed_company_ids read scope.
	allowedCall func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
}

func newReferenceMultiCompanyFixture(t *testing.T, h *diffHarness, prefix, login, password string) *multiCompanyFixture {
	t.Helper()
	admin := func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		result, class, err := h.odooExecuteKW(t, model, method, args, kwargs)
		if err != nil {
			t.Fatalf("reference %s.%s transport failure: %v", model, method, err)
		}
		return result, class
	}
	mustCreate := func(model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := admin(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("reference create %s %v: %+v", model, values, class)
		}
		return firstID(result)
	}

	f := &multiCompanyFixture{}
	companyA := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoA"})
	companyB := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoB"})
	userID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User", "login": login, "password": password,
		"company_id": companyA, "company_ids": []interface{}{[]interface{}{6, 0, []interface{}{companyA}}},
	})
	userAllID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User AB", "login": login + "-ab", "password": password,
		"company_id": companyA, "company_ids": []interface{}{[]interface{}{6, 0, []interface{}{companyA, companyB}}},
	})
	partnerA := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PA", "company_id": companyA})
	partnerB := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PB", "company_id": companyB})
	shared := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PS"})
	f.companyA, f.companyB, f.partnerA, f.partnerB, f.shared = companyA, companyB, partnerA, partnerB, shared

	t.Cleanup(func() {
		// Deleting a user or company leaves its partner behind; remove those too.
		var extraPartners []interface{}
		collect := func(model string, id int64) {
			rows, _ := admin(t, model, "read", []interface{}{[]interface{}{id}}, map[string]interface{}{"fields": []interface{}{"partner_id"}})
			if list, ok := rows.([]interface{}); ok && len(list) == 1 {
				if pair, ok := list[0].(map[string]interface{})["partner_id"].([]interface{}); ok && len(pair) > 0 {
					extraPartners = append(extraPartners, pair[0])
				}
			}
		}
		collect("res.users", userID)
		collect("res.users", userAllID)
		collect("res.company", companyA)
		collect("res.company", companyB)
		admin(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerA, partnerB, shared}}, nil)
		admin(t, "res.users", "unlink", []interface{}{[]interface{}{userID, userAllID}}, nil)
		admin(t, "res.company", "unlink", []interface{}{[]interface{}{companyA, companyB}}, nil)
		admin(t, "res.partner", "unlink", []interface{}{extraPartners}, nil)
	})

	user := &OdooAdapter{BaseURL: h.odoo.BaseURL, DB: h.odoo.DB}
	if _, err := user.Authenticate(h.ctx, login, password); err != nil {
		t.Fatalf("reference login as the restricted user: %v", err)
	}
	userAll := &OdooAdapter{BaseURL: h.odoo.BaseURL, DB: h.odoo.DB}
	if _, err := userAll.Authenticate(h.ctx, login+"-ab", password); err != nil {
		t.Fatalf("reference login as the two-company user: %v", err)
	}
	session := func(adapter *OdooAdapter) func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		return func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			if kwargs == nil {
				kwargs = map[string]interface{}{}
			}
			result, class, err := h.rawJSONRPC(t, strings.TrimRight(adapter.BaseURL, "/")+"/jsonrpc", "", map[string]interface{}{
				"jsonrpc": "2.0", "method": "call", "id": 1,
				"params": map[string]interface{}{
					"service": "object", "method": "execute_kw",
					"args": []interface{}{adapter.DB, adapter.UID, adapter.APIKey, "res.partner", method, args, kwargs},
				},
			})
			if err != nil {
				t.Fatalf("reference res.partner.%s transport failure: %v", method, err)
			}
			return result, class
		}
	}
	f.call = session(user)
	f.adminCall = session(h.odoo)
	f.allowedCall = session(userAll)
	return f
}

func newGodoMultiCompanyFixture(t *testing.T, h *diffHarness, prefix, login, password string) *multiCompanyFixture {
	t.Helper()
	admin := func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		result, class, err := h.godoExecuteKW(t, model, method, args, kwargs)
		if err != nil {
			t.Fatalf("godo %s.%s transport failure: %v", model, method, err)
		}
		return result, class
	}
	mustCreate := func(model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := admin(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("godo create %s %v: %+v", model, values, class)
		}
		return firstID(result)
	}

	f := &multiCompanyFixture{}
	companyA := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoA"})
	companyB := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoB"})

	// godo has no base.group_user: give the user a group that may use
	// res.partner, as the reference's default internal-user group does.
	groupID := mustCreate("res.groups", map[string]interface{}{"name": prefix + " partner users"})
	models, class := admin(t, "ir.model", "search", []interface{}{[]interface{}{[]interface{}{"model", "=", "res.partner"}}}, nil)
	if class != nil || resultLen(models) != 1 {
		t.Fatalf("godo ir.model lookup for res.partner: %v %+v", models, class)
	}
	accessID := mustCreate("ir.model.access", map[string]interface{}{
		"name": prefix + " partner access", "model_id": firstID(models), "group_id": groupID,
		"perm_read": true, "perm_write": true, "perm_create": true, "perm_unlink": true,
	})
	userID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User", "login": login, "password": password, "active": true,
		"company_id": companyA, "groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupID}}},
	})
	// godo keeps memberships outside res.users (there is no company_ids field).
	if err := h.godo.ModelRequest(h.ctx, http.MethodPut, fmt.Sprintf("/api/v1/user-memberships/user/%d", userID),
		map[string]interface{}{"company_ids": []int64{companyA}}, nil); err != nil {
		t.Fatalf("godo set memberships: %v", err)
	}
	userAllID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User AB", "login": login + "-ab", "password": password, "active": true,
		"company_id": companyA, "groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupID}}},
	})
	if err := h.godo.ModelRequest(h.ctx, http.MethodPut, fmt.Sprintf("/api/v1/user-memberships/user/%d", userAllID),
		map[string]interface{}{"company_ids": []int64{companyA, companyB}}, nil); err != nil {
		t.Fatalf("godo set two-company memberships: %v", err)
	}
	partnerA := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PA", "company_id": companyA})
	partnerB := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PB", "company_id": companyB})
	shared := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PS"})
	f.companyA, f.companyB, f.partnerA, f.partnerB, f.shared = companyA, companyB, partnerA, partnerB, shared

	t.Cleanup(func() {
		admin(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerA, partnerB, shared}}, nil)
		admin(t, "res.users", "unlink", []interface{}{[]interface{}{userID, userAllID}}, nil)
		admin(t, "ir.model.access", "unlink", []interface{}{[]interface{}{accessID}}, nil)
		admin(t, "res.groups", "unlink", []interface{}{[]interface{}{groupID}}, nil)
		admin(t, "res.company", "unlink", []interface{}{[]interface{}{companyA, companyB}}, nil)
	})

	user := &GodoAdapter{BaseURL: h.godo.BaseURL}
	if _, err := user.Login(h.ctx, login, password); err != nil {
		t.Fatalf("godo login as the restricted user: %v", err)
	}
	userAll := &GodoAdapter{BaseURL: h.godo.BaseURL}
	if _, err := userAll.Login(h.ctx, login+"-ab", password); err != nil {
		t.Fatalf("godo login as the two-company user: %v", err)
	}
	session := func(adapter *GodoAdapter, query string) func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		return func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			if kwargs == nil {
				kwargs = map[string]interface{}{}
			}
			result, class, err := h.rawJSONRPC(t, adapter.BaseURL+"/jsonrpc"+query, adapter.Token, map[string]interface{}{
				"jsonrpc": "2.0", "method": "call", "id": 1,
				"params": map[string]interface{}{
					"service": "object", "method": "execute_kw",
					"args": []interface{}{"godo", 2, "session", "res.partner", method, args, kwargs},
				},
			})
			if err != nil {
				t.Fatalf("godo res.partner.%s transport failure: %v", method, err)
			}
			return result, class
		}
	}
	f.call = session(user, "")
	// The two-company user's default company is A; a JSON-RPC context can widen
	// or narrow the read scope via allowed_company_ids (SEC-004).
	f.allowedCall = session(userAll, "")
	// A godo superuser is scoped to one company at a time, chosen with the
	// company_id query parameter; the admin checks look at company B's record.
	f.adminCall = session(h.godo, fmt.Sprintf("?company_id=%d", companyB))
	return f
}

func requireNoRPCError(t *testing.T, godoErr, refErr *rpcErrorClass) {
	t.Helper()
	if godoErr != nil || refErr != nil {
		t.Fatalf("expected both calls to succeed, got godo=%+v reference=%+v", godoErr, refErr)
	}
}

// sortedNames projects read rows to their sorted names; ids differ between
// the systems and are never compared.
func sortedNames(rows interface{}) []interface{} {
	list, _ := rows.([]interface{})
	names := make([]string, 0, len(list))
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			names = append(names, fmt.Sprint(record["name"]))
		}
	}
	sort.Strings(names)
	out := make([]interface{}, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

// namesEqual reports whether the read rows project to exactly the wanted names,
// ignoring order.
func namesEqual(rows interface{}, want ...string) bool {
	got := sortedNames(rows)
	if len(got) != len(want) {
		return false
	}
	sorted := append([]string(nil), want...)
	sort.Strings(sorted)
	for i := range sorted {
		if got[i] != sorted[i] {
			return false
		}
	}
	return true
}

// requireIDs fails when a row lacks its id; the reference always returns it.
func requireIDs(t *testing.T, label string, rows interface{}) {
	t.Helper()
	list, _ := rows.([]interface{})
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			if _, has := record["id"]; !has {
				t.Errorf("%s returned a row without its id: %v", label, record)
			}
		}
	}
}
