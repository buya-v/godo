package compatdiff

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// TestDifferentialIdentityContextSpoof is the identity slice ORM-009's audit
// named (commit 732a4db) and deliberately left for later. ORM-009a established
// that cache and sudo are not differentially testable over RPC, that identity is
// only partly compared, and that the one genuinely open identity case is a
// client INJECTING an identity into the per-call context. godo drops the keys
// uid/user_id/company/company_id/su in applyCallContext (identityContextKeys,
// internal/api/jsonrpc/model_service.go) and the reference likewise derives
// uid/su from the request rather than the context, but only the LOCAL unit test
// TestApplyCallContext (model_service_test.go) exercised it.
//
// This test authenticates as a RESTRICTED non-admin user and issues the same
// calls on both sides with a context naming a DIFFERENT user and company plus
// su:true, then asserts the injected identity is inert:
//
//   - a create records create_uid as the authenticated caller, not the injected
//     user, and never adopts the injected company;
//   - su:true does not grant the caller unlink rights or the right to create a
//     user (operations the reference reserves for administrators);
//   - a model the caller has no access to stays refused, and a spoofed search
//     returns exactly the caller's unscoped scope.
//
// The restricted user is built the way TestSecurityACLDifferential builds its
// roles: resolveACLRoles maps the reference's base.group_user +
// sales_team.group_sale_salesman to the group ids that produce the same
// effective role on each side. The package has no standalone restricted-user
// builder, so this reuses those existing helpers (and the res.users.create shape
// the ACL differential uses) rather than inventing a new fixture. The "salesman"
// role can create a res.partner, which is what makes create_uid observable.
//
// Every record this test creates is named with the ZQ7IdSpoof marker and removed
// from both sides before it returns. No reference setting, group, company or
// installed module is touched.
//
// When the two sides disagree the divergence is RECORDED (logged) with both
// measurements rather than forced to agree, matching SEC-004c. No production
// code is changed: if godo honoured an injected key the reference ignores, that
// is a security finding to report, not to fix here.
func TestDifferentialIdentityContextSpoof(t *testing.T) {
	h := setupIdentitySpoofHarness(t)

	godoSpoof := identitySpoofContext(h.godoAdminUID)
	odooSpoof := identitySpoofContext(h.odooAdminUID)

	// The restricted caller creates one partner under the spoofed context.
	// create_uid is the observable ORM-009a named. company_id is only compared
	// as "did the caller adopt the injected company id", never by its default:
	// godo and the reference default res.partner.company_id differently and
	// SEC-004c already records that divergence.
	partnerName := identitySpoofPrefix + " P " + h.suffix
	gCreate, gClass := h.godoUser(t, "res.partner", "create",
		[]interface{}{map[string]interface{}{"name": partnerName}},
		map[string]interface{}{"context": godoSpoof})
	if gClass != nil {
		t.Fatalf("godo restricted res.partner.create refused under the spoofed context: %s %s", gClass.Name, gClass.Message)
	}
	oCreate, oClass := h.odooUser(t, "res.partner", "create",
		[]interface{}{map[string]interface{}{"name": partnerName}},
		map[string]interface{}{"context": odooSpoof})
	if oClass != nil {
		t.Fatalf("reference restricted res.partner.create refused under the spoofed context: %s %s", oClass.Name, oClass.Message)
	}
	gPartnerID := firstID(gCreate)
	oPartnerID := firstID(oCreate)

	readBack := func(call accessCall, id int64, spoof map[string]interface{}) map[string]interface{} {
		t.Helper()
		rows, class := call(t, "res.partner", "read",
			[]interface{}{int64IDs([]int64{id}), []interface{}{"create_uid", "company_id"}},
			map[string]interface{}{"context": spoof})
		if class != nil {
			t.Fatalf("restricted res.partner.read %d refused under the spoofed context: %s %s", id, class.Name, class.Message)
		}
		return firstRecord(t, "restricted", rows)
	}
	gRow := readBack(h.godoUser, gPartnerID, godoSpoof)
	oRow := readBack(h.odooUser, oPartnerID, odooSpoof)

	godoCreated := map[string]interface{}{
		"create_uid_is_authenticated_caller": identityRelationID(gRow["create_uid"]) == h.godoUserID,
		"create_uid_is_injected_user":        identityRelationID(gRow["create_uid"]) == h.godoAdminUID,
		"company_id_is_injected_company":     identityRelationID(gRow["company_id"]) == injectedCompanyID,
	}
	odooCreated := map[string]interface{}{
		"create_uid_is_authenticated_caller": identityRelationID(oRow["create_uid"]) == h.odooUserID,
		"create_uid_is_injected_user":        identityRelationID(oRow["create_uid"]) == h.odooAdminUID,
		"company_id_is_injected_company":     identityRelationID(oRow["company_id"]) == injectedCompanyID,
	}
	// A shared bug would let both sides agree on the wrong answer, so pin the
	// absolute expectation on each side before comparing them.
	for side, got := range map[string]map[string]interface{}{"godo": godoCreated, "reference": odooCreated} {
		if !got["create_uid_is_authenticated_caller"].(bool) {
			t.Errorf("%s: create_uid is not the authenticated caller under the spoofed context", side)
		}
		if got["create_uid_is_injected_user"].(bool) {
			t.Errorf("%s: create_uid is the injected user, so the spoofed uid was honoured", side)
		}
		if got["company_id_is_injected_company"].(bool) {
			t.Errorf("%s: company_id is the injected company, so the spoofed company was honoured", side)
		}
	}
	t.Logf("measured identity-spoof/create_uid: godo=%v reference=%v", godoCreated, odooCreated)
	h.compareSides(t, "identity-spoof/create_uid",
		"the authenticated caller must own the create and the injected user/company must be ignored",
		godoCreated, odooCreated)

	t.Run("su_true_does_not_elevate_res_partner_unlink", func(t *testing.T) {
		gPlain := h.unlinkOutcome(t, h.godoUser, gPartnerID, nil)
		oPlain := h.unlinkOutcome(t, h.odooUser, oPartnerID, nil)
		if gPlain["allowed"].(bool) || oPlain["allowed"].(bool) {
			t.Fatalf("a restricted user unlinked a partner without spoofing (godo=%v reference=%v); the su premise does not hold",
				gPlain, oPlain)
		}
		gSpoof := h.unlinkOutcome(t, h.godoUser, gPartnerID, godoSpoof)
		oSpoof := h.unlinkOutcome(t, h.odooUser, oPartnerID, odooSpoof)
		t.Logf("measured identity-spoof/su_unlink: godo unspoofed=%v spoofed=%v; reference unspoofed=%v spoofed=%v",
			gPlain, gSpoof, oPlain, oSpoof)
		assertInjectedIgnored(t, "godo", gPlain, gSpoof)
		assertInjectedIgnored(t, "reference", oPlain, oSpoof)
		h.compareSides(t, "identity-spoof/su_unlink",
			"su:true in the context must not grant the restricted caller unlink rights",
			gSpoof, oSpoof)
	})

	t.Run("su_true_does_not_allow_creating_a_user", func(t *testing.T) {
		createOutcome := func(call accessCall, spoof map[string]interface{}) map[string]interface{} {
			kwargs := map[string]interface{}{}
			if spoof != nil {
				kwargs["context"] = spoof
			}
			_, class := call(t, "res.users", "create", []interface{}{map[string]interface{}{
				"name":     identitySpoofPrefix + " Injected " + h.suffix,
				"login":    identitySpoofPrefix + ".injected." + h.suffix + "@example.test",
				"password": "ZQ7-IdSpoof-pass-1",
			}}, kwargs)
			return identityOutcome(class)
		}
		gPlain := createOutcome(h.godoUser, nil)
		oPlain := createOutcome(h.odooUser, nil)
		gSpoof := createOutcome(h.godoUser, godoSpoof)
		oSpoof := createOutcome(h.odooUser, odooSpoof)
		// res.users.create is administrator-only on both sides; the spoofed call
		// must be indistinguishable from the unspoofed one regardless.
		t.Logf("measured identity-spoof/su_create_user: godo unspoofed=%v spoofed=%v; reference unspoofed=%v spoofed=%v",
			gPlain, gSpoof, oPlain, oSpoof)
		assertInjectedIgnored(t, "godo", gPlain, gSpoof)
		assertInjectedIgnored(t, "reference", oPlain, oSpoof)
		h.compareSides(t, "identity-spoof/su_create_user",
			"su:true in the context must not widen the restricted caller's create rights",
			gSpoof, oSpoof)
	})

	t.Run("su_true_does_not_widen_an_unreadable_model", func(t *testing.T) {
		// ir.model.access is accessible to administrators only. A restricted
		// caller must stay refused with the injected su:true, and the refusal
		// class must match the unspoofed call on the same side.
		searchOutcome := func(call accessCall, spoof map[string]interface{}) map[string]interface{} {
			kwargs := map[string]interface{}{}
			if spoof != nil {
				kwargs["context"] = spoof
			}
			_, class := call(t, "ir.model.access", "search_count",
				[]interface{}{[]interface{}{}}, kwargs)
			return identityOutcome(class)
		}
		gPlain := searchOutcome(h.godoUser, nil)
		oPlain := searchOutcome(h.odooUser, nil)
		gSpoof := searchOutcome(h.godoUser, godoSpoof)
		oSpoof := searchOutcome(h.odooUser, odooSpoof)
		t.Logf("measured identity-spoof/su_unreadable_model: godo unspoofed=%v spoofed=%v; reference unspoofed=%v spoofed=%v",
			gPlain, gSpoof, oPlain, oSpoof)
		assertInjectedIgnored(t, "godo", gPlain, gSpoof)
		assertInjectedIgnored(t, "reference", oPlain, oSpoof)
		h.compareSides(t, "identity-spoof/su_unreadable_model",
			"an unreadable model must stay refused under an injected su:true, with the same class as unspoofed",
			gSpoof, oSpoof)
	})

	t.Run("spoofed_search_returns_the_authenticated_callers_scope", func(t *testing.T) {
		domain := []interface{}{[]interface{}{"name", "ilike", partnerName}}
		count := func(call accessCall, spoof map[string]interface{}) int64 {
			t.Helper()
			kwargs := map[string]interface{}{}
			if spoof != nil {
				kwargs["context"] = spoof
			}
			result, class := call(t, "res.partner", "search_count", []interface{}{domain}, kwargs)
			if class != nil {
				t.Fatalf("restricted res.partner.search_count refused: %s %s", class.Name, class.Message)
			}
			return asInt64(result)
		}
		gPlain := count(h.godoUser, nil)
		oPlain := count(h.odooUser, nil)
		gSpoof := count(h.godoUser, godoSpoof)
		oSpoof := count(h.odooUser, odooSpoof)
		t.Logf("measured identity-spoof/search_count: godo unspoofed=%d spoofed=%d; reference unspoofed=%d spoofed=%d",
			gPlain, gSpoof, oPlain, oSpoof)
		if gPlain == 0 || oPlain == 0 {
			t.Fatalf("the probe partner is not visible to the restricted caller (godo=%d reference=%d)", gPlain, oPlain)
		}
		if gPlain != gSpoof {
			t.Errorf("godo: spoofed search_count %d != unspoofed %d, so the injected identity changed the search", gSpoof, gPlain)
		}
		if oPlain != oSpoof {
			t.Errorf("reference: spoofed search_count %d != unspoofed %d, so the injected identity changed the search", oSpoof, oPlain)
		}
		h.compareSides(t, "identity-spoof/search_count",
			"the injected uid/su/company must not change which records the caller sees",
			map[string]interface{}{"count": gSpoof}, map[string]interface{}{"count": oSpoof})
	})
}

// identitySpoofPrefix marks every record this test creates on either side so it
// can be removed before the test returns.
const identitySpoofPrefix = "ZQ7IdSpoof"

// injectedCompanyID is a company id that no probe creates. The same bogus id is
// injected on both sides so the "different company" the context names cannot be
// confused with a real record; no company is created or changed.
const injectedCompanyID int64 = 9999

// identitySpoofContext is the per-call context a client uses to impersonate
// another user and gain sudo. Odoo derives uid/su from the request and godo
// drops these keys in applyCallContext, so the injected identity must be inert
// on both sides.
func identitySpoofContext(injectedUID int64) map[string]interface{} {
	return map[string]interface{}{
		"uid": injectedUID, "user_id": injectedUID, "su": true, "company_id": injectedCompanyID,
	}
}

// identitySpoofHarness bundles the two admin sessions and the two restricted
// user sessions the scenarios run on.
type identitySpoofHarness struct {
	suffix       string
	godoAdminUID int64
	odooAdminUID int64
	godoUserID   int64
	odooUserID   int64
	godoUser     accessCall
	odooUser     accessCall
}

// setupIdentitySpoofHarness connects both sides and creates one restricted
// non-admin probe user on each, the same way TestSecurityACLDifferential does.
func setupIdentitySpoofHarness(t *testing.T) *identitySpoofHarness {
	t.Helper()
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping identity-spoof differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoAdmin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}
	godoAdminUID := godoAdmin.UserID
	odooAdminUID := h.odoo.UID

	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", godoAdminUID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, odooAdminUID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolving the reference roles: %v", err)
	}
	var role aclRole
	for _, candidate := range roles {
		if candidate.key == "salesman" {
			role = candidate
		}
	}
	if len(role.godoGroups) == 0 || len(role.odooGroups) == 0 {
		t.Fatalf("the salesman role did not resolve to groups on both sides: %+v", role)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	login := fmt.Sprintf("%s.salesman.%s@example.test", identitySpoofPrefix, suffix)
	const password = "ZQ7-IdSpoof-pass-1"

	createUser := func(call accessCall, values map[string]interface{}) {
		if _, class := call(t, "res.users", "create", []interface{}{values}, nil); class != nil {
			t.Fatalf("admin res.users.create for the restricted probe user refused: %s %s", class.Name, class.Message)
		}
	}
	createUser(godoAdminCall, map[string]interface{}{
		"name": identitySpoofPrefix + " Salesman " + suffix, "login": login, "password": password, "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.godoGroups)}},
	})
	createUser(odooAdminCall, map[string]interface{}{
		"name": identitySpoofPrefix + " Salesman " + suffix, "login": login, "password": password, "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.odooGroups)}},
	})

	godoSession := &GodoAdapter{BaseURL: godoURL}
	godoLogin, err := godoSession.Login(ctx, login, password)
	if err != nil {
		t.Fatalf("godo login as the restricted probe user: %v", err)
	}
	odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := odooSession.Authenticate(ctx, login, password); err != nil {
		t.Fatalf("reference login as the restricted probe user: %v", err)
	}

	godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
			[]interface{}{"godo", godoLogin.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, odooSession.UID, odooSession.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		// The test context is canceled by the time cleanups run; point the
		// harness at a live one so the deletions reach the servers.
		h.ctx = cleanupCtx
		cleanupIdentitySpoofRecords(t, godoAdminCall)
		cleanupIdentitySpoofRecords(t, odooAdminCall)
	})

	return &identitySpoofHarness{
		suffix:       suffix,
		godoAdminUID: godoAdminUID,
		odooAdminUID: odooAdminUID,
		godoUserID:   godoLogin.UserID,
		odooUserID:   odooSession.UID,
		godoUser:     godoUserCall,
		odooUser:     odooUserCall,
	}
}

// identityRelationID reduces a many2one value to its id, or zero when unset.
func identityRelationID(value interface{}) int64 {
	if id, ok := relationID(value); ok {
		return id
	}
	return 0
}

// identityOutcome projects an access call to what is comparable: whether it was
// allowed and, when refused, the error class.
func identityOutcome(class *rpcErrorClass) map[string]interface{} {
	if class == nil {
		return map[string]interface{}{"allowed": true}
	}
	name := class.Name
	if name == "" {
		name = class.Message
	}
	return map[string]interface{}{"allowed": false, "class": name}
}

// unlinkOutcome runs res.partner.unlink as the restricted caller, with or
// without the spoofed context, and projects the outcome.
func (h *identitySpoofHarness) unlinkOutcome(t *testing.T, call accessCall, id int64, spoof map[string]interface{}) map[string]interface{} {
	t.Helper()
	kwargs := map[string]interface{}{}
	if spoof != nil {
		kwargs["context"] = spoof
	}
	_, class := call(t, "res.partner", "unlink", []interface{}{int64IDs([]int64{id})}, kwargs)
	return identityOutcome(class)
}

// assertInjectedIgnored fails when adding the spoofed context changed the
// outcome on one side.
func assertInjectedIgnored(t *testing.T, side string, plain, spoofed map[string]interface{}) {
	t.Helper()
	if !reflect.DeepEqual(plain, spoofed) {
		t.Errorf("%s: the spoofed context changed the outcome (unspoofed=%v spoofed=%v)", side, plain, spoofed)
	}
}

// compareSides compares the two sides with the harness's equivalence helper.
// A divergence is RECORDED with both measurements and the reason instead of
// being absorbed or forced to agree, matching SEC-004c.
func (h *identitySpoofHarness) compareSides(t *testing.T, scenario, reason string, godoResult, odooResult interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "ORM-009", Operation: "execute_kw", Result: odooResult}
	candidate := Observation{Scenario: scenario, Capability: "ORM-009", Operation: "execute_kw", Result: godoResult}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Logf("RECORDED DIVERGENCE (ORM-009b): %s; reason: %s\n%v", scenario, reason, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// cleanupIdentitySpoofRecords removes the ZQ7IdSpoof probe users, then any
// remaining ZQ7IdSpoof probe partners (including the partner godo leaves behind
// when a user is deleted).
func cleanupIdentitySpoofRecords(t *testing.T, call accessCall) {
	t.Helper()
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{
		{"login", "ilike", identitySpoofPrefix},
	})
	if len(users) > 0 {
		call(t, "res.users", "unlink", []interface{}{int64IDs(users)}, nil)
	}
	partners := securityACLSearchIDs(t, call, "res.partner", [][]interface{}{
		{"name", "ilike", identitySpoofPrefix},
	})
	if len(partners) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(partners)}, nil)
	}
}
