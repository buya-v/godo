package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// securityACLPrefix names every record this test creates. The pinned reference
// is shared, so all of them are deleted before the test returns.
const securityACLPrefix = "ZQ7SecAcl"

// aclPerms is the effective ACL for one model on one side: whether the group
// may read, write, create and unlink.
type aclPerms struct {
	read, write, create, unlink bool
}

// aclModelSpec describes one model in the matrix and how to build the records
// the CRUD calls operate on. Users are always probed against an admin-owned
// record whose owner field points at them, so a refusable cell is decided by
// the ACL or the record rule rather than by accidental invisibility.
type aclModelSpec struct {
	model      string
	ownerField string
	writeField string
	// target is created by admin and then read/written/unlinked as the user.
	target func(name string, ownerID, partnerID int64) map[string]interface{}
	// create is the payload the user submits to probe create permission.
	create func(name string, ownerID, partnerID int64) map[string]interface{}
}

// aclRole is one of the three reference roles under test, with the group ids
// that produce the same effective role set on each side.
type aclRole struct {
	key        string
	godoGroups []int64
	odooGroups []int64
}

// TestSecurityACLDifferential is the SEC-001 user/group CRUD matrix. For each of
// three roles -- base.group_user, sales_team.group_sale_salesman and
// sales_team.group_sale_manager -- it creates a ZQ7 user on godo and the pinned
// Odoo 18 reference, then calls create, read, write and unlink over JSON-RPC as
// that user on res.partner, sale.order, product.product and crm.lead. Every cell
// is compared for allowed/refused and, when refused, for the AccessError class.
//
// The expected matrix is pinned from the reference ACL rows (godo_ref_apps):
//
//	group             res.partner        sale.order         product.product    crm.lead
//	base.group_user   R                  -                  R                  -
//	sale_salesman     RWC                RWC                R                  RWC
//	sale_manager      RWC                RWCU               RWCU               RWCU
//
// The reference reaches sale_manager via the implied chain, and Odoo stores the
// implied groups on the user; godo's security layer does not expand
// res.groups_implied_rel, so the closure is written explicitly on both sides to
// give each user the same effective role set.
func TestSecurityACLDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping security ACL differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoAdmin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	// godo ignores the uid slot in execute_kw and takes identity from the
	// bearer token, but the session uid is passed anyway so the wire call
	// matches the reference's shape and never names a stale/deleted user.
	godoAdminUID := godoAdmin.UserID
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v; "+
			"set ODOO_REFERENCE_APPS_DB to a database with the sales/crm/product modules installed", refDB, err)
	}
	// Each target model must exist on the reference; otherwise the database is
	// not the apps reference this capability is measured against.
	for _, spec := range securityACLModels() {
		var fieldInfo map[string]interface{}
		if err := h.odoo.ExecuteKW(ctx, spec.model, "fields_get",
			[]interface{}{[]interface{}{"id"}}, nil, &fieldInfo); err != nil {
			t.Skipf("Odoo reference database %q has no %s model (%v); "+
				"set ODOO_REFERENCE_APPS_DB to a database with the sales/crm/product modules installed", refDB, spec.model, err)
		}
	}

	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", godoAdminUID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolve ACL groups: %v", err)
	}

	// Remove any ZQ7SecAcl leftovers from an interrupted earlier run before
	// seeding. Orders and leads go before their partners, users before theirs.
	cleanupSecurityACLRecords(t, godoAdminCall)
	cleanupSecurityACLRecords(t, odooAdminCall)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-SecAcl-pass-1"

	gRecords := map[string][]int64{}
	oRecords := map[string][]int64{}
	addRecord := func(records map[string][]int64, model string, id int64) {
		if id > 0 {
			records[model] = append(records[model], id)
		}
	}
	createAs := func(t *testing.T, call accessCall, model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := call(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s.create %v refused by admin: %s %s", model, values, class.Name, class.Message)
		}
		return firstID(result)
	}

	// One admin-owned partner is the sale.order partner for both the targets
	// and the user-submitted creates. res.partner unlink is denied to all three
	// roles, so it cannot disappear mid-matrix.
	gPartner := createAs(t, godoAdminCall, "res.partner", map[string]interface{}{"name": securityACLPrefix + " Partner " + suffix})
	oPartner := createAs(t, odooAdminCall, "res.partner", map[string]interface{}{"name": securityACLPrefix + " Partner " + suffix})
	addRecord(gRecords, "res.partner", gPartner)
	addRecord(oRecords, "res.partner", oPartner)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		// The test context is canceled by the time cleanups run; point the
		// harness at a live one so the deletions below actually reach the servers.
		h.ctx = cleanupCtx
		gc := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
				[]interface{}{"godo", godoAdminUID, "admin", model, method, args, emptyIfNil(kwargs)})
		})
		oc := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			return h.rawModelCall(t, refURL+"/jsonrpc", "",
				[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
		})
		unlinkRecordSet(t, gc, gRecords)
		unlinkRecordSet(t, oc, oRecords)
		// cleanupSecurityACLRecords deletes orders before users and partners,
		// then users, then any remaining partners.
		cleanupSecurityACLRecords(t, gc)
		cleanupSecurityACLRecords(t, oc)
	})

	specs := securityACLModels()

	for _, role := range roles {
		role := role
		login := fmt.Sprintf("%s.%s.%s@example.test", securityACLPrefix, role.key, suffix)
		t.Run(role.key, func(t *testing.T) {
			gUser := createAs(t, godoAdminCall, "res.users", map[string]interface{}{
				"name": securityACLPrefix + " " + role.key, "login": login, "password": password, "active": true,
				"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.godoGroups)}},
			})
			oUser := createAs(t, odooAdminCall, "res.users", map[string]interface{}{
				"name": securityACLPrefix + " " + role.key, "login": login, "password": password, "active": true,
				"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.odooGroups)}},
			})
			addRecord(gRecords, "res.users", gUser)
			addRecord(oRecords, "res.users", oUser)

			godoSession := &GodoAdapter{BaseURL: godoURL}
			godoSessionLogin, err := godoSession.Login(ctx, login, password)
			if err != nil {
				t.Fatalf("godo login as %s: %v", role.key, err)
			}
			godoSessionUID := godoSessionLogin.UserID
			odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
			if _, err := odooSession.Authenticate(ctx, login, password); err != nil {
				t.Fatalf("reference login as %s: %v", role.key, err)
			}
			godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
				t.Helper()
				return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
					[]interface{}{"godo", godoSessionUID, "admin", model, method, args, emptyIfNil(kwargs)})
			})
			odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
				t.Helper()
				return h.rawModelCall(t, refURL+"/jsonrpc", "",
					[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
			})

			for _, spec := range specs {
				spec := spec
				t.Run(spec.model, func(t *testing.T) {
					gTarget := createAs(t, godoAdminCall, spec.model, spec.target(securityACLPrefix+" "+role.key+" "+spec.model, gUser, gPartner))
					oTarget := createAs(t, odooAdminCall, spec.model, spec.target(securityACLPrefix+" "+role.key+" "+spec.model, oUser, oPartner))
					addRecord(gRecords, spec.model, gTarget)
					addRecord(oRecords, spec.model, oTarget)

					want := securityACLExpectation(role.key, spec.model)

					// read
					g := exerciseProjectAccess(t, "godo", godoUserCall, spec.model, "read", []interface{}{int64IDs([]int64{gTarget}), []interface{}{"id"}}, nil)
					o := exerciseProjectAccess(t, "reference", odooUserCall, spec.model, "read", []interface{}{int64IDs([]int64{oTarget}), []interface{}{"id"}}, nil)
					compareProjectAccess(t, role.key+"/"+spec.model+"/read", g, o, want.read)

					// write
					g = exerciseProjectAccess(t, "godo", godoUserCall, spec.model, "write",
						[]interface{}{int64IDs([]int64{gTarget}), map[string]interface{}{spec.writeField: securityACLPrefix + " W"}}, nil)
					o = exerciseProjectAccess(t, "reference", odooUserCall, spec.model, "write",
						[]interface{}{int64IDs([]int64{oTarget}), map[string]interface{}{spec.writeField: securityACLPrefix + " W"}}, nil)
					compareProjectAccess(t, role.key+"/"+spec.model+"/write", g, o, want.write)

					// create
					g = exerciseProjectAccess(t, "godo", godoUserCall, spec.model, "create",
						[]interface{}{spec.create(securityACLPrefix+" "+role.key+" "+spec.model+" New", gUser, gPartner)}, nil)
					o = exerciseProjectAccess(t, "reference", odooUserCall, spec.model, "create",
						[]interface{}{spec.create(securityACLPrefix+" "+role.key+" "+spec.model+" New", oUser, oPartner)}, nil)
					compareProjectAccess(t, role.key+"/"+spec.model+"/create", g, o, want.create)

					// unlink (the target only exists while read/write above ran)
					g = exerciseProjectAccess(t, "godo", godoUserCall, spec.model, "unlink",
						[]interface{}{int64IDs([]int64{gTarget})}, nil)
					o = exerciseProjectAccess(t, "reference", odooUserCall, spec.model, "unlink",
						[]interface{}{int64IDs([]int64{oTarget})}, nil)
					compareProjectAccess(t, role.key+"/"+spec.model+"/unlink", g, o, want.unlink)
				})
			}
		})
	}

	// SEC-002b: the sale.order salesman scope the reference's 'Personal
	// Orders' rule defines. A salesman reads and writes its own orders and the
	// unassigned ones; an order owned by another salesman is refused. godo used
	// to ship a single group-less sale.order rule that restricted nobody
	// (backend/internal/security/record_rules.go applies a non-global rule only
	// to users in its groups); migration 000011 replaces it with the same
	// group-bound rules.
	t.Run("salesman_sale_order_scope", func(t *testing.T) {
		var salesman aclRole
		for _, role := range roles {
			if role.key == "salesman" {
				salesman = role
			}
		}
		if len(salesman.godoGroups) == 0 || len(salesman.odooGroups) == 0 {
			t.Fatalf("salesman role not resolved: %+v", salesman)
		}

		// The order owner is a second salesman, distinct from the reader.
		ownerLogin := fmt.Sprintf("%s.owner.%s@example.test", securityACLPrefix, suffix)
		readerLogin := fmt.Sprintf("%s.reader.%s@example.test", securityACLPrefix, suffix)
		gOwner := createAs(t, godoAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " salesman owner", "login": ownerLogin, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesman.godoGroups)}},
		})
		oOwner := createAs(t, odooAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " salesman owner", "login": ownerLogin, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesman.odooGroups)}},
		})
		gReader := createAs(t, godoAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " salesman reader", "login": readerLogin, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesman.godoGroups)}},
		})
		oReader := createAs(t, odooAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " salesman reader", "login": readerLogin, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(salesman.odooGroups)}},
		})
		addRecord(gRecords, "res.users", gOwner)
		addRecord(oRecords, "res.users", oOwner)
		addRecord(gRecords, "res.users", gReader)
		addRecord(oRecords, "res.users", oReader)

		godoReaderSession := &GodoAdapter{BaseURL: godoURL}
		godoReaderLogin, err := godoReaderSession.Login(ctx, readerLogin, password)
		if err != nil {
			t.Fatalf("godo login as salesman reader: %v", err)
		}
		odooReaderSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
		if _, err := odooReaderSession.Authenticate(ctx, readerLogin, password); err != nil {
			t.Fatalf("reference login as salesman reader: %v", err)
		}
		godoReaderCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, godoURL+"/jsonrpc", godoReaderSession.Token,
				[]interface{}{"godo", godoReaderLogin.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
		})
		odooReaderCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, refURL+"/jsonrpc", "",
				[]interface{}{refDB, odooReaderSession.UID, password, model, method, args, emptyIfNil(kwargs)})
		})

		// One order owned by the other salesman, and one with no salesman.
		gForeign := createAs(t, godoAdminCall, "sale.order", map[string]interface{}{
			"partner_id": gPartner, "user_id": gOwner, "origin": securityACLPrefix + " Foreign Order " + suffix,
		})
		oForeign := createAs(t, odooAdminCall, "sale.order", map[string]interface{}{
			"partner_id": oPartner, "user_id": oOwner, "origin": securityACLPrefix + " Foreign Order " + suffix,
		})
		gUnassigned := createAs(t, godoAdminCall, "sale.order", map[string]interface{}{
			"partner_id": gPartner, "user_id": false, "origin": securityACLPrefix + " Unassigned Order " + suffix,
		})
		oUnassigned := createAs(t, odooAdminCall, "sale.order", map[string]interface{}{
			"partner_id": oPartner, "user_id": false, "origin": securityACLPrefix + " Unassigned Order " + suffix,
		})
		addRecord(gRecords, "sale.order", gForeign)
		addRecord(oRecords, "sale.order", oForeign)
		addRecord(gRecords, "sale.order", gUnassigned)
		addRecord(oRecords, "sale.order", oUnassigned)

		// The group-bound rules are effective where godo consults ir.rule:
		// 'Personal Orders' is applied to search/count/read_group, so neither
		// side lists another salesman's order in a search_read while both list
		// the unassigned one. This is the layer the migration changes.
		foreignDomain := []interface{}{[]interface{}{[]interface{}{"id", "=", gForeign}}}
		odooForeignDomain := []interface{}{[]interface{}{[]interface{}{"id", "=", oForeign}}}
		gRows, gClass := godoReaderCall(t, "sale.order", "search_read", foreignDomain,
			map[string]interface{}{"fields": []interface{}{"id"}})
		oRows, oClass := odooReaderCall(t, "sale.order", "search_read", odooForeignDomain,
			map[string]interface{}{"fields": []interface{}{"id"}})
		if gClass != nil || oClass != nil {
			t.Errorf("salesman/sale.order/foreign/search_read refused: godo=%s reference=%s",
				accessClassString(gClass), accessClassString(oClass))
		} else if gn, on := len(asMapList(gRows)), len(asMapList(oRows)); gn != 0 || on != 0 {
			t.Errorf("salesman/sale.order/foreign/search_read listed another salesman's order: godo=%d rows reference=%d rows, want 0 on both", gn, on)
		} else {
			t.Logf("equivalent: salesman/sale.order/foreign/search_read lists 0 rows on both systems")
		}
		unassignedDomain := []interface{}{[]interface{}{[]interface{}{"id", "=", gUnassigned}}}
		odooUnassignedDomain := []interface{}{[]interface{}{[]interface{}{"id", "=", oUnassigned}}}
		gRows, gClass = godoReaderCall(t, "sale.order", "search_read", unassignedDomain,
			map[string]interface{}{"fields": []interface{}{"id"}})
		oRows, oClass = odooReaderCall(t, "sale.order", "search_read", odooUnassignedDomain,
			map[string]interface{}{"fields": []interface{}{"id"}})
		if gClass != nil || oClass != nil {
			t.Errorf("salesman/sale.order/unassigned/search_read refused: godo=%s reference=%s",
				accessClassString(gClass), accessClassString(oClass))
		} else if gn, on := len(asMapList(gRows)), len(asMapList(oRows)); gn != 1 || on != 1 {
			t.Errorf("salesman/sale.order/unassigned/search_read listed the unassigned order: godo=%d rows reference=%d rows, want 1 on both", gn, on)
		} else {
			t.Logf("equivalent: salesman/sale.order/unassigned/search_read lists 1 row on both systems")
		}

		// SEC-002c: the by-id read/write paths now consult ir.rule (operations
		// RequireRecordRules), so another salesman's order is refused on both
		// sides, not only in search.
		g := exerciseProjectAccess(t, "godo", godoReaderCall, "sale.order", "read",
			[]interface{}{int64IDs([]int64{gForeign}), []interface{}{"id"}}, nil)
		o := exerciseProjectAccess(t, "reference", odooReaderCall, "sale.order", "read",
			[]interface{}{int64IDs([]int64{oForeign}), []interface{}{"id"}}, nil)
		compareProjectAccess(t, "salesman/sale.order/foreign/read", g, o, false)

		g = exerciseProjectAccess(t, "godo", godoReaderCall, "sale.order", "write",
			[]interface{}{int64IDs([]int64{gForeign}), map[string]interface{}{"origin": securityACLPrefix + " Foreign W"}}, nil)
		o = exerciseProjectAccess(t, "reference", odooReaderCall, "sale.order", "write",
			[]interface{}{int64IDs([]int64{oForeign}), map[string]interface{}{"origin": securityACLPrefix + " Foreign W"}}, nil)
		compareProjectAccess(t, "salesman/sale.order/foreign/write", g, o, false)

		// SEC-002c: the same enforcement covers crm.lead, whose reference
		// 'Personal Leads' rule hides another salesman's lead. A foreign lead
		// is created by admin (owner is the other salesman) and read/written as
		// the reader; both sides must refuse.
		gForeignLead := createAs(t, godoAdminCall, "crm.lead", map[string]interface{}{
			"name": securityACLPrefix + " Foreign Lead " + suffix, "user_id": gOwner,
		})
		oForeignLead := createAs(t, odooAdminCall, "crm.lead", map[string]interface{}{
			"name": securityACLPrefix + " Foreign Lead " + suffix, "user_id": oOwner,
		})
		addRecord(gRecords, "crm.lead", gForeignLead)
		addRecord(oRecords, "crm.lead", oForeignLead)

		g = exerciseProjectAccess(t, "godo", godoReaderCall, "crm.lead", "read",
			[]interface{}{int64IDs([]int64{gForeignLead}), []interface{}{"id"}}, nil)
		o = exerciseProjectAccess(t, "reference", odooReaderCall, "crm.lead", "read",
			[]interface{}{int64IDs([]int64{oForeignLead}), []interface{}{"id"}}, nil)
		compareProjectAccess(t, "salesman/crm.lead/foreign/read", g, o, false)

		g = exerciseProjectAccess(t, "godo", godoReaderCall, "crm.lead", "write",
			[]interface{}{int64IDs([]int64{gForeignLead}), map[string]interface{}{"name": securityACLPrefix + " Foreign Lead W"}}, nil)
		o = exerciseProjectAccess(t, "reference", odooReaderCall, "crm.lead", "write",
			[]interface{}{int64IDs([]int64{oForeignLead}), map[string]interface{}{"name": securityACLPrefix + " Foreign Lead W"}}, nil)
		compareProjectAccess(t, "salesman/crm.lead/foreign/write", g, o, false)

		// Allowed on both: an unassigned order.
		g = exerciseProjectAccess(t, "godo", godoReaderCall, "sale.order", "read",
			[]interface{}{int64IDs([]int64{gUnassigned}), []interface{}{"id"}}, nil)
		o = exerciseProjectAccess(t, "reference", odooReaderCall, "sale.order", "read",
			[]interface{}{int64IDs([]int64{oUnassigned}), []interface{}{"id"}}, nil)
		compareProjectAccess(t, "salesman/sale.order/unassigned/read", g, o, true)

		g = exerciseProjectAccess(t, "godo", godoReaderCall, "sale.order", "write",
			[]interface{}{int64IDs([]int64{gUnassigned}), map[string]interface{}{"origin": securityACLPrefix + " Unassigned W"}}, nil)
		o = exerciseProjectAccess(t, "reference", odooReaderCall, "sale.order", "write",
			[]interface{}{int64IDs([]int64{oUnassigned}), map[string]interface{}{"origin": securityACLPrefix + " Unassigned W"}}, nil)
		compareProjectAccess(t, "salesman/sale.order/unassigned/write", g, o, true)

		// SEC-002d: the reference also checks a newly created record against the
		// caller's rules. As the reader, create a lead/order assigned to the
		// other salesman (hidden by the rule) and one unassigned (allowed). The
		// reference outcome decides; an allowed create is registered for teardown.
		createOutcome := func(side string, records map[string][]int64, model string, result interface{}, class *rpcErrorClass) accessOutcome {
			outcome := accessOutcome{allowed: class == nil, class: class}
			if outcome.allowed {
				addRecord(records, model, firstID(result))
			}
			t.Logf("%s: %s.create -> allowed=%v (class %s)", side, model, outcome.allowed, accessClassString(class))
			return outcome
		}

		gRes, gClass := godoReaderCall(t, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": securityACLPrefix + " Reader Foreign Lead " + suffix, "user_id": gOwner,
		}}, nil)
		oRes, oClass := odooReaderCall(t, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": securityACLPrefix + " Reader Foreign Lead " + suffix, "user_id": oOwner,
		}}, nil)
		compareProjectAccess(t, "salesman/crm.lead/foreign/create",
			createOutcome("godo", gRecords, "crm.lead", gRes, gClass),
			createOutcome("reference", oRecords, "crm.lead", oRes, oClass), false)

		gRes, gClass = godoReaderCall(t, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": securityACLPrefix + " Reader Unassigned Lead " + suffix, "user_id": false,
		}}, nil)
		oRes, oClass = odooReaderCall(t, "crm.lead", "create", []interface{}{map[string]interface{}{
			"name": securityACLPrefix + " Reader Unassigned Lead " + suffix, "user_id": false,
		}}, nil)
		compareProjectAccess(t, "salesman/crm.lead/unassigned/create",
			createOutcome("godo", gRecords, "crm.lead", gRes, gClass),
			createOutcome("reference", oRecords, "crm.lead", oRes, oClass), true)

		gRes, gClass = godoReaderCall(t, "sale.order", "create", []interface{}{map[string]interface{}{
			"partner_id": gPartner, "user_id": gOwner, "origin": securityACLPrefix + " Reader Foreign Order " + suffix,
		}}, nil)
		oRes, oClass = odooReaderCall(t, "sale.order", "create", []interface{}{map[string]interface{}{
			"partner_id": oPartner, "user_id": oOwner, "origin": securityACLPrefix + " Reader Foreign Order " + suffix,
		}}, nil)
		compareProjectAccess(t, "salesman/sale.order/foreign/create",
			createOutcome("godo", gRecords, "sale.order", gRes, gClass),
			createOutcome("reference", oRecords, "sale.order", oRes, oClass), false)

		gRes, gClass = godoReaderCall(t, "sale.order", "create", []interface{}{map[string]interface{}{
			"partner_id": gPartner, "user_id": false, "origin": securityACLPrefix + " Reader Unassigned Order " + suffix,
		}}, nil)
		oRes, oClass = odooReaderCall(t, "sale.order", "create", []interface{}{map[string]interface{}{
			"partner_id": oPartner, "user_id": false, "origin": securityACLPrefix + " Reader Unassigned Order " + suffix,
		}}, nil)
		compareProjectAccess(t, "salesman/sale.order/unassigned/create",
			createOutcome("godo", gRecords, "sale.order", gRes, gClass),
			createOutcome("reference", oRecords, "sale.order", oRes, oClass), true)
	})
}

// resolveACLRoles maps the three reference roles to the group ids that produce
// the same effective role set on each side. godo exposes no ir.model.data, so
// its groups are resolved from the named res.partner ACL rows; the reference
// uses the xml ids, and the implied chain (manager implies salesman implies
// user) is written explicitly on both sides.
func resolveACLRoles(t *testing.T, godoAdminCall, odooAdminCall accessCall) ([]aclRole, error) {
	t.Helper()
	godoACLNames := map[string]string{
		"user":     "res.partner user",
		"salesman": "res.partner salesman",
		"manager":  "res.partner sales manager",
	}
	godoGID := map[string]int64{}
	for key, name := range godoACLNames {
		result, class := godoAdminCall(t, "ir.model.access", "search_read",
			[]interface{}{[]interface{}{[]interface{}{"name", "=", name}}},
			map[string]interface{}{"fields": []interface{}{"group_id"}})
		if class != nil {
			return nil, fmt.Errorf("godo ir.model.access search_read %q: %s %s", name, class.Name, class.Message)
		}
		rows := asMapList(result)
		if len(rows) != 1 {
			return nil, fmt.Errorf("godo ACL %q rows = %d, want 1", name, len(rows))
		}
		id, ok := relationID(rows[0]["group_id"])
		if !ok || id == 0 {
			return nil, fmt.Errorf("godo ACL %q has no group_id: %v", name, rows[0]["group_id"])
		}
		godoGID[key] = id
	}

	odooXMLIDs := map[string][2]string{
		"user":     {"base", "group_user"},
		"salesman": {"sales_team", "group_sale_salesman"},
		"manager":  {"sales_team", "group_sale_manager"},
	}
	odooGID := map[string]int64{}
	for key, xmlid := range odooXMLIDs {
		result, class := odooAdminCall(t, "ir.model.data", "search_read",
			[]interface{}{[]interface{}{[]interface{}{"module", "=", xmlid[0]}, []interface{}{"name", "=", xmlid[1]}}},
			map[string]interface{}{"fields": []interface{}{"res_id"}})
		if class != nil {
			return nil, fmt.Errorf("reference ir.model.data search_read %s.%s: %s %s", xmlid[0], xmlid[1], class.Name, class.Message)
		}
		rows := asMapList(result)
		if len(rows) != 1 {
			return nil, fmt.Errorf("reference xmlid %s.%s rows = %d, want 1", xmlid[0], xmlid[1], len(rows))
		}
		id := asInt64(rows[0]["res_id"])
		if id == 0 {
			return nil, fmt.Errorf("reference xmlid %s.%s res_id is zero", xmlid[0], xmlid[1])
		}
		odooGID[key] = id
	}

	return []aclRole{
		{key: "user", godoGroups: []int64{godoGID["user"]}, odooGroups: []int64{odooGID["user"]}},
		{key: "salesman", godoGroups: []int64{godoGID["user"], godoGID["salesman"]}, odooGroups: []int64{odooGID["user"], odooGID["salesman"]}},
		{key: "manager", godoGroups: []int64{godoGID["user"], godoGID["salesman"], godoGID["manager"]}, odooGroups: []int64{odooGID["user"], odooGID["salesman"], odooGID["manager"]}},
	}, nil
}

// securityACLExpectation pins the reference's effective ACL for one role and
// model, derived from the ir_model_access rows measured against godo_ref_apps.
func securityACLExpectation(role, model string) aclPerms {
	switch role {
	case "user":
		switch model {
		case "res.partner", "product.product":
			return aclPerms{read: true}
		}
	case "salesman":
		switch model {
		case "res.partner", "sale.order", "crm.lead":
			return aclPerms{read: true, write: true, create: true}
		case "product.product":
			return aclPerms{read: true}
		}
	case "manager":
		switch model {
		case "res.partner":
			return aclPerms{read: true, write: true, create: true}
		case "sale.order", "product.product", "crm.lead":
			return aclPerms{read: true, write: true, create: true, unlink: true}
		}
	}
	return aclPerms{}
}

// securityACLModels is the CRUD matrix surface.
func securityACLModels() []aclModelSpec {
	return []aclModelSpec{
		{
			model: "res.partner", writeField: "name",
			target: func(name string, _, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
			create: func(name string, _, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
		},
		{
			model: "sale.order", ownerField: "user_id", writeField: "origin",
			target: func(name string, ownerID, partnerID int64) map[string]interface{} {
				return map[string]interface{}{"partner_id": partnerID, "user_id": ownerID, "origin": name}
			},
			create: func(name string, _, partnerID int64) map[string]interface{} {
				return map[string]interface{}{"partner_id": partnerID, "origin": name}
			},
		},
		{
			model: "product.product", writeField: "name",
			target: func(name string, _, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
			create: func(name string, _, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
		},
		{
			model: "crm.lead", ownerField: "user_id", writeField: "name",
			target: func(name string, ownerID, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name, "user_id": ownerID}
			},
			create: func(name string, _, _ int64) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
		},
	}
}

// unlinkRecordSet deletes every tracked record, deepest relation first: orders
// and leads before partners, users before their partners.
func unlinkRecordSet(t *testing.T, call accessCall, records map[string][]int64) {
	t.Helper()
	order := []string{"sale.order", "crm.lead", "product.product", "res.users", "res.partner"}
	for _, model := range order {
		if ids := records[model]; len(ids) > 0 {
			call(t, model, "unlink", []interface{}{int64IDs(ids)}, nil)
		}
	}
}

// cleanupSecurityACLUsers removes ZQ7SecAcl users and the partners they own.
func cleanupSecurityACLUsers(t *testing.T, call accessCall) {
	t.Helper()
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{
		{"login", "ilike", securityACLPrefix},
	})
	var partners []int64
	for _, userID := range users {
		rows, class := call(t, "res.users", "read", []interface{}{int64IDs([]int64{userID}), []interface{}{"partner_id"}}, nil)
		if class != nil {
			continue
		}
		for _, row := range asMapList(rows) {
			if id, ok := relationID(row["partner_id"]); ok && id != 0 {
				partners = append(partners, id)
			}
		}
	}
	if len(users) > 0 {
		call(t, "res.users", "unlink", []interface{}{int64IDs(users)}, nil)
	}
	if ids := uniqueIDs(partners); len(ids) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
}

// cleanupSecurityACLRecords removes ZQ7SecAcl probe rows on one side in
// dependency order: records that reference users and partners first (sale.order
// against the ZQ7 partners and users, then crm.lead and product.product), then
// res.users, then res.partner. godo's sale_order.user_id foreign key is NO
// ACTION, so an order left behind blocks its user's unlink, and deleting a
// partner first orphans its orders -- hence every probe is found by its own ZQ7
// marker (origin/name) or by its ZQ7 owner, not only through a partner.
func cleanupSecurityACLRecords(t *testing.T, call accessCall) {
	t.Helper()
	partners := securityACLSearchIDs(t, call, "res.partner", [][]interface{}{
		{"name", "ilike", securityACLPrefix},
	})
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{
		{"login", "ilike", securityACLPrefix},
	})
	var orderIDs []int64
	orderIDs = append(orderIDs, securityACLSearchIDs(t, call, "sale.order", [][]interface{}{
		{"origin", "ilike", securityACLPrefix},
	})...)
	if len(partners) > 0 {
		orderIDs = append(orderIDs, securityACLSearchIDs(t, call, "sale.order", [][]interface{}{
			{"partner_id", "in", int64IDs(partners)},
		})...)
	}
	if len(users) > 0 {
		orderIDs = append(orderIDs, securityACLSearchIDs(t, call, "sale.order", [][]interface{}{
			{"user_id", "in", int64IDs(users)},
		})...)
	}
	if ids := uniqueIDs(orderIDs); len(ids) > 0 {
		call(t, "sale.order", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	for _, model := range []string{"crm.lead", "product.product"} {
		if ids := securityACLSearchIDs(t, call, model, [][]interface{}{
			{"name", "ilike", securityACLPrefix},
		}); len(ids) > 0 {
			call(t, model, "unlink", []interface{}{int64IDs(ids)}, nil)
		}
	}
	cleanupSecurityACLUsers(t, call)
	// Search the partners again: since MAIL-001d every godo user owns a
	// partner named after it, which cleanupSecurityACLUsers has just deleted,
	// and an unlink naming a deleted id is refused as a whole, leaving the
	// remaining probe partners behind.
	if partners = securityACLSearchIDs(t, call, "res.partner", [][]interface{}{
		{"name", "ilike", securityACLPrefix},
	}); len(partners) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(partners)}, nil)
	}
}

// securityACLSearchIDs runs one search per alternative condition and returns
// the union of the matching ids. Each entry is a single [field, op, value]
// leaf, wrapped into the outer domain list Odoo requires; passing the bare leaf
// as the whole domain made godo treat a 3-element list as match-all and the
// cleanup unlinked every user. A refused or failing search contributes nothing.
func securityACLSearchIDs(t *testing.T, call accessCall, model string, conditions [][]interface{}) []int64 {
	t.Helper()
	var ids []int64
	for _, condition := range conditions {
		domain := []interface{}{condition}
		result, class := call(t, model, "search", []interface{}{domain}, nil)
		if class != nil {
			continue
		}
		ids = append(ids, toInt64Slice(result)...)
	}
	return uniqueIDs(ids)
}

func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
