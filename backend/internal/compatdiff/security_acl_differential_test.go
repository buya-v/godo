package compatdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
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

	// SEC-001a: res.users.is_superuser is a deliberate, recorded godo
	// divergence. The pinned Odoo 18 reference declares no such field -- it
	// derives superuser from the user id (SUPERUSER_ID = 1) -- while godo
	// sources the request context's superuser flag from a stored boolean
	// column. Pin the reference half here so the divergence cannot drift
	// unnoticed; this call only reads fields_get and creates no record.
	odooUsersFields, class := odooAdminCall(t, "res.users", "fields_get",
		[]interface{}{[]interface{}{"is_superuser"}}, nil)
	if class != nil {
		t.Errorf("reference res.users.fields_get(is_superuser): %s %s", class.Name, class.Message)
	} else if fields, ok := odooUsersFields.(map[string]interface{}); !ok {
		t.Errorf("reference res.users.fields_get returned %T, want an object keyed by field name", odooUsersFields)
	} else if _, present := fields["is_superuser"]; present {
		t.Errorf("pinned reference res.users now declares is_superuser; SEC-001a records that the reference derives superuser from SUPERUSER_ID = 1 and declares no such field, so this divergence has drifted")
	}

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

			// SEC-001b: TECH-001a found that over JSON-RPC godo refuses a
			// restricted salesman's search_read on ir.attachment where the
			// reference allows it. Generalise that measurement to the shared
			// models whose ir.model.access seeding differs, reusing the
			// salesman the CRUD matrix above already built.
			if role.key == "salesman" {
				probeSharedModelReads(t, godoAdminCall, odooAdminCall, godoUserCall, odooUserCall,
					createAs, gRecords, oRecords, suffix)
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

		// SEC-002e: compose the rules each side ALREADY carries. Odoo composes
		// ir.rule as (AND of globals) AND (OR of the group rules the user is in);
		// the reference's sale.order set is a GLOBAL company rule plus the
		// 'User: Own Documents Only' group rule (and rules for groups this
		// salesman is not in), while godo has only the group rule. Seed one order
		// per decisive case and compare the SET of seeded ids the restricted
		// salesman can see, so pre-existing orders cannot pollute the result.
		probeSaleOrderRuleComposition(t, godoAdminCall, odooAdminCall, godoReaderCall, odooReaderCall,
			createAs, gRecords, oRecords, gPartner, oPartner, gReader, oReader, gOwner, oOwner, suffix)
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
	order := []string{"account.journal", "account.payment.term", "account.incoterms", "account.tax", "sale.order", "crm.lead", "product.product", "res.users", "res.partner"}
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

// mailTemplateEditorGroupXMLID is the reference's external id for the group
// godo now mirrors. Measured read-only in the pinned reference
// (godo_ref_apps): ir.model.data mail.group_mail_template_editor -> res.groups
// 14, name "Mail Template Editor", category Technical, implied_ids empty. The
// separate mail.Quotation Templates group (res.groups 58) is not this one.
const mailTemplateEditorGroupXMLID = "group_mail_template_editor"

// mailTemplateEditorACLName is the ir.model.access row mail migration 000011
// adds on godo, granting create/write/unlink to the template-editor group. godo
// exposes no ir.model.data over RPC, so the differential resolves godo's group
// from this row, exactly as resolveACLRoles resolves the sales groups from
// their named res.partner ACL rows.
const mailTemplateEditorACLName = "mail.template.editor"

// resolveMailTemplateEditorGroup returns the group whose members may create and
// edit every mail.template on each side: godo's "Mail Template Editor" group
// looked up through the ACL row migration 000011 inserts, and the reference's
// mail.group_mail_template_editor xmlid.
func resolveMailTemplateEditorGroup(t *testing.T, godoAdminCall, odooAdminCall accessCall) (int64, int64, error) {
	t.Helper()
	result, class := godoAdminCall(t, "ir.model.access", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"name", "=", mailTemplateEditorACLName}}},
		map[string]interface{}{"fields": []interface{}{"group_id"}})
	if class != nil {
		return 0, 0, fmt.Errorf("godo ir.model.access search_read %q: %s %s", mailTemplateEditorACLName, class.Name, class.Message)
	}
	rows := asMapList(result)
	if len(rows) != 1 {
		return 0, 0, fmt.Errorf("godo ACL %q rows = %d, want 1", mailTemplateEditorACLName, len(rows))
	}
	godoGroup, ok := relationID(rows[0]["group_id"])
	if !ok || godoGroup == 0 {
		return 0, 0, fmt.Errorf("godo ACL %q has no group_id: %v", mailTemplateEditorACLName, rows[0]["group_id"])
	}

	result, class = odooAdminCall(t, "ir.model.data", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"module", "=", "mail"}, []interface{}{"name", "=", mailTemplateEditorGroupXMLID}}},
		map[string]interface{}{"fields": []interface{}{"res_id"}})
	if class != nil {
		return 0, 0, fmt.Errorf("reference ir.model.data search_read mail.%s: %s %s", mailTemplateEditorGroupXMLID, class.Name, class.Message)
	}
	rows = asMapList(result)
	if len(rows) != 1 {
		return 0, 0, fmt.Errorf("reference xmlid mail.%s rows = %d, want 1", mailTemplateEditorGroupXMLID, len(rows))
	}
	odooGroup := asInt64(rows[0]["res_id"])
	if odooGroup == 0 {
		return 0, 0, fmt.Errorf("reference xmlid mail.%s res_id is zero", mailTemplateEditorGroupXMLID)
	}
	return godoGroup, odooGroup, nil
}

// cleanupMailTemplateProbes removes the ZQ7SecAcl mail.template probes first --
// they name the probe users as create_uid/user_id -- and then runs the shared
// security-ACL cleanup for the users and partners.
func cleanupMailTemplateProbes(t *testing.T, call accessCall) {
	t.Helper()
	if ids := securityACLSearchIDs(t, call, "mail.template", [][]interface{}{
		{"name", "ilike", securityACLPrefix},
	}); len(ids) > 0 {
		call(t, "mail.template", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	cleanupSecurityACLRecords(t, call)
}

// TestSecurityACLMailTemplateDifferential is the MAIL-002h comparison: what a
// plain internal user may do to a mail.template on godo and on the pinned Odoo
// 18 reference, and what the template-editor group may do.
//
// Measured read-only in godo_ref_apps: mail.template has three ir.model.access
// rows -- base.group_user "mail.template", mail.group_mail_template_editor
// "mail.template_editor" and base.group_system "mail.template_system" -- and
// all three grant read/write/create/unlink. The restriction a plain internal
// user actually sees is a record rule: "Employees can only modify templates
// they have created or been assigned" (groups base.group_user, perm_write/
// create/unlink, domain ['|',('create_uid','=',user.id),('user_id','=',user.id)])
// refuses the write/unlink of a template the user neither created nor owns,
// while "Mail Template Editors - Edit All Templates" (groups
// mail.group_mail_template_editor + base.group_system, domain [(1,'=',1)]) lets
// the editor group edit everyone's templates. godo has no per-operation record
// rules, so migration 000011 expresses the same policy at the ACL layer:
// base.group_user keeps read and create/write/unlink move to the editor group.
// The differential therefore compares the effective outcome -- a plain internal
// user reads but may not write or unlink an admin-owned template on either
// side, and the editor group may edit it on both -- and records the
// create-by-plain-user divergence the two mechanisms cannot reconcile.
func TestSecurityACLMailTemplateDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping mail template editor differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoAdmin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	godoAdminUID := godoAdmin.UserID
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}
	var fieldInfo map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "mail.template", "fields_get",
		[]interface{}{[]interface{}{"id"}}, nil, &fieldInfo); err != nil {
		t.Skipf("Odoo reference database %q has no mail.template model (%v)", refDB, err)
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
	var godoUserGroup, odooUserGroup int64
	for _, role := range roles {
		if role.key == "user" {
			godoUserGroup, odooUserGroup = role.godoGroups[0], role.odooGroups[0]
		}
	}
	if godoUserGroup == 0 || odooUserGroup == 0 {
		t.Fatalf("could not resolve base.group_user: godo=%d reference=%d", godoUserGroup, odooUserGroup)
	}
	godoEditorGroup, odooEditorGroup, err := resolveMailTemplateEditorGroup(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolve mail template editor group: %v", err)
	}
	if godoEditorGroup == godoUserGroup {
		t.Fatalf("godo mail.template.editor group_id %d is base.group_user; migration 000011 did not create a distinct group", godoEditorGroup)
	}

	// The reference group the slice mirrors: same name, and no implied groups,
	// so membership is exactly what the ACL rows above grant. godo seeds the
	// group with no implied groups either -- its registry declares no
	// implied-groups relation, so implied_ids is NOT a field godo can read (a
	// read naming an undeclared field is a caller error, not an empty result).
	// Read name on both sides; read and assert implied_ids on the reference
	// only, where the field is declared.
	assertTemplateEditorGroup := func(t *testing.T, side string, call accessCall, groupID int64, fields []interface{}, assertImplied bool) {
		t.Helper()
		result, class := call(t, "res.groups", "read",
			[]interface{}{[]interface{}{groupID}, fields}, nil)
		if class != nil {
			t.Fatalf("%s: res.groups.read %d: %s %s", side, groupID, class.Name, class.Message)
		}
		rows := asMapList(result)
		if len(rows) != 1 {
			t.Fatalf("%s: res.groups.read %d rows = %d, want 1", side, groupID, len(rows))
		}
		if name := fmt.Sprint(rows[0]["name"]); name != "Mail Template Editor" {
			t.Errorf("%s: template-editor group %d name = %q, want %q", side, groupID, name, "Mail Template Editor")
		}
		if !assertImplied {
			return
		}
		if implied := toInt64Slice(rows[0]["implied_ids"]); len(implied) != 0 {
			t.Errorf("%s: template-editor group %d implied_ids = %v, want none (the reference's group implies nothing)", side, groupID, implied)
		}
	}
	assertTemplateEditorGroup(t, "godo", godoAdminCall, godoEditorGroup, []interface{}{"name"}, false)
	assertTemplateEditorGroup(t, "reference", odooAdminCall, odooEditorGroup, []interface{}{"name", "implied_ids"}, true)

	cleanupMailTemplateProbes(t, godoAdminCall)
	cleanupMailTemplateProbes(t, odooAdminCall)

	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		cleanupMailTemplateProbes(t, godoAdminCall)
		cleanupMailTemplateProbes(t, odooAdminCall)
	})

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-SecAcl-pass-1"
	createAs := func(t *testing.T, call accessCall, model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := call(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s.create %v refused by admin: %s %s", model, values, class.Name, class.Message)
		}
		return firstID(result)
	}
	templateValues := func(body string) map[string]interface{} {
		return map[string]interface{}{
			"name":      securityACLPrefix + " Template " + suffix,
			"subject":   securityACLPrefix + " subject",
			"body_html": body,
		}
	}

	// The admin-owned template both probe identities act on.
	gTemplate := createAs(t, godoAdminCall, "mail.template", templateValues(securityACLPrefix+" admin body"))
	oTemplate := createAs(t, odooAdminCall, "mail.template", templateValues(securityACLPrefix+" admin body"))

	// The administrator keeps edit rights on mail.template on both sides: the
	// migration narrows only base.group_user and must not disturb
	// access_mail.template_admin (the reference's mail.template_system).
	gAdminWrite := exerciseProjectAccess(t, "godo", godoAdminCall, "mail.template", "write",
		[]interface{}{int64IDs([]int64{gTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " admin re-edit"}}, nil)
	oAdminWrite := exerciseProjectAccess(t, "reference", odooAdminCall, "mail.template", "write",
		[]interface{}{int64IDs([]int64{oTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " admin re-edit"}}, nil)
	compareProjectAccess(t, "admin/mail.template/write", gAdminWrite, oAdminWrite, true)

	// A plain internal user and a template editor, both in base.group_user.
	userLogin := func(role string) string {
		return fmt.Sprintf("%s.%s.%s@example.test", securityACLPrefix, role, suffix)
	}
	createAs(t, godoAdminCall, "res.users", map[string]interface{}{
		"name": securityACLPrefix + " User " + suffix, "login": userLogin("user"), "password": password,
		"email": userLogin("user"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs([]int64{godoUserGroup})}},
	})
	createAs(t, odooAdminCall, "res.users", map[string]interface{}{
		"name": securityACLPrefix + " User " + suffix, "login": userLogin("user"), "password": password,
		"email": userLogin("user"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs([]int64{odooUserGroup})}},
	})
	createAs(t, godoAdminCall, "res.users", map[string]interface{}{
		"name": securityACLPrefix + " Editor " + suffix, "login": userLogin("editor"), "password": password,
		"email": userLogin("editor"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs([]int64{godoUserGroup, godoEditorGroup})}},
	})
	createAs(t, odooAdminCall, "res.users", map[string]interface{}{
		"name": securityACLPrefix + " Editor " + suffix, "login": userLogin("editor"), "password": password,
		"email": userLogin("editor"), "active": true,
		"groups_id": []interface{}{[]interface{}{6, 0, int64IDs([]int64{odooUserGroup, odooEditorGroup})}},
	})

	t.Run("acl-rows", func(t *testing.T) {
		godoRows := mailAccessRows(t, "godo", godoAdminCall, "mail.template")
		odooRows := mailAccessRows(t, "reference", odooAdminCall, "mail.template")
		t.Logf("reference ir.model.access mail.template: %s", formatMailAccessRows(odooRows))
		t.Logf("godo ir.model.access mail.template: %s", formatMailAccessRows(godoRows))

		full := mailAccessPerms{read: true, write: true, create: true, unlink: true}
		readOnly := mailAccessPerms{read: true}
		expectRow := func(side string, rows []mailAccessRow, group string, want mailAccessPerms) {
			t.Helper()
			if len(rows) != 1 {
				t.Errorf("%s: mail.template ir.model.access rows for %s = %d, want 1", side, group, len(rows))
				return
			}
			if rows[0].perms != want {
				t.Errorf("%s: mail.template %s perms = %s, want %s", side, group, rows[0].perms, want)
				return
			}
			t.Logf("%s: mail.template %s (%s) = %s", side, group, rows[0].name, rows[0].perms)
		}
		expectRow("reference", mailAccessRowForGroup(odooRows, odooUserGroup), "base.group_user", full)
		expectRow("reference", mailAccessRowForGroup(odooRows, odooEditorGroup), "mail.group_mail_template_editor", full)
		expectRow("godo", mailAccessRowForGroup(godoRows, godoUserGroup), "base.group_user", readOnly)
		expectRow("godo", mailAccessRowForGroup(godoRows, godoEditorGroup), "mail.group_mail_template_editor", full)

		// The migration must not narrow the administration row: administrators
		// keep full mail.template rights (godo's base.group_system equivalent,
		// the same shape as the reference's mail.template_system(4)=rwcu).
		var godoAdminRow []mailAccessRow
		for _, row := range godoRows {
			if row.name == "access_mail.template_admin" {
				godoAdminRow = append(godoAdminRow, row)
			}
		}
		expectRow("godo", godoAdminRow, "administration", full)

		t.Logf("recorded divergence: the reference grants base.group_user the full mail.template ACL and narrows it with the record rule \"Employees can only modify templates they have created or been assigned\"; godo encodes the same effective policy in the ACL row itself (base.group_user read only, create/write/unlink on the template-editor group), because godo has no per-operation record rules")
	})

	t.Run("plain-internal-user", func(t *testing.T) {
		godoSession := &GodoAdapter{BaseURL: godoURL}
		godoUser, err := godoSession.Login(ctx, userLogin("user"), password)
		if err != nil {
			t.Fatalf("godo login as the ZQ7 internal user failed: %v", err)
		}
		odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
		if _, err := odooSession.Authenticate(ctx, userLogin("user"), password); err != nil {
			t.Fatalf("reference login as the ZQ7 internal user failed: %v", err)
		}
		godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
				[]interface{}{"godo", godoUser.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
		})
		odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, refURL+"/jsonrpc", "",
				[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
		})

		// Reading the admin-owned template is allowed on both sides: the
		// reference's employee rule has perm_read false.
		gRead := exerciseProjectAccess(t, "godo", godoUserCall, "mail.template", "read",
			[]interface{}{int64IDs([]int64{gTemplate}), []interface{}{"body_html"}}, nil)
		oRead := exerciseProjectAccess(t, "reference", odooUserCall, "mail.template", "read",
			[]interface{}{int64IDs([]int64{oTemplate}), []interface{}{"body_html"}}, nil)
		compareProjectAccess(t, "plain-internal/mail.template/read", gRead, oRead, true)

		// Writing a body on a template the user neither created nor owns is the
		// criterion: refused by the reference's employee rule and by godo's ACL.
		gWrite := exerciseProjectAccess(t, "godo", godoUserCall, "mail.template", "write",
			[]interface{}{int64IDs([]int64{gTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " user body"}}, nil)
		oWrite := exerciseProjectAccess(t, "reference", odooUserCall, "mail.template", "write",
			[]interface{}{int64IDs([]int64{oTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " user body"}}, nil)
		compareProjectAccess(t, "plain-internal/mail.template/write", gWrite, oWrite, false)

		gUnlink := exerciseProjectAccess(t, "godo", godoUserCall, "mail.template", "unlink",
			[]interface{}{int64IDs([]int64{gTemplate})}, nil)
		oUnlink := exerciseProjectAccess(t, "reference", odooUserCall, "mail.template", "unlink",
			[]interface{}{int64IDs([]int64{oTemplate})}, nil)
		compareProjectAccess(t, "plain-internal/mail.template/unlink", gUnlink, oUnlink, false)

		// Recorded divergence, not fixed: the reference's employee rule allows
		// the create because the new record's create_uid is the user, while
		// godo's ACL layer refuses it outright -- godo cannot express the
		// ownership allowance without per-operation record rules.
		gCreate := exerciseProjectAccess(t, "godo", godoUserCall, "mail.template", "create",
			[]interface{}{templateValues(securityACLPrefix + " user created body")}, nil)
		oCreate := exerciseProjectAccess(t, "reference", odooUserCall, "mail.template", "create",
			[]interface{}{templateValues(securityACLPrefix + " user created body")}, nil)
		if !oCreate.allowed {
			t.Errorf("pinned reference refused a plain internal user's mail.template.create (class %s); the employee rule's create permission changed", accessClassString(oCreate.class))
		}
		if gCreate.allowed {
			t.Errorf("godo allowed a plain internal user to create a mail.template; mail migration 000011 should gate create on the template-editor group")
		}
		t.Logf("recorded divergence: plain-internal/mail.template/create godo allowed=%v reference allowed=%v (reference employee rule permits creating a template the user will own)",
			gCreate.allowed, oCreate.allowed)
	})

	t.Run("template-editor", func(t *testing.T) {
		godoSession := &GodoAdapter{BaseURL: godoURL}
		godoEditor, err := godoSession.Login(ctx, userLogin("editor"), password)
		if err != nil {
			t.Fatalf("godo login as the ZQ7 template editor failed: %v", err)
		}
		odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
		if _, err := odooSession.Authenticate(ctx, userLogin("editor"), password); err != nil {
			t.Fatalf("reference login as the ZQ7 template editor failed: %v", err)
		}
		godoEditorCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
				[]interface{}{"godo", godoEditor.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
		})
		odooEditorCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return h.rawModelCall(t, refURL+"/jsonrpc", "",
				[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
		})

		// The editor group may edit a template it does not own ("Mail Template
		// Editors - Edit All Templates" on the reference, the editor ACL row on
		// godo), which is what separates it from a plain internal user.
		gWrite := exerciseProjectAccess(t, "godo", godoEditorCall, "mail.template", "write",
			[]interface{}{int64IDs([]int64{gTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " editor body"}}, nil)
		oWrite := exerciseProjectAccess(t, "reference", odooEditorCall, "mail.template", "write",
			[]interface{}{int64IDs([]int64{oTemplate}), map[string]interface{}{"body_html": securityACLPrefix + " editor body"}}, nil)
		compareProjectAccess(t, "template-editor/mail.template/write-foreign", gWrite, oWrite, true)

		gCreate := exerciseProjectAccess(t, "godo", godoEditorCall, "mail.template", "create",
			[]interface{}{templateValues(securityACLPrefix + " editor created body")}, nil)
		oCreate := exerciseProjectAccess(t, "reference", odooEditorCall, "mail.template", "create",
			[]interface{}{templateValues(securityACLPrefix + " editor created body")}, nil)
		if !gCreate.allowed || !oCreate.allowed {
			t.Errorf("editor mail.template.create: godo allowed=%v reference allowed=%v, want true on both", gCreate.allowed, oCreate.allowed)
		}
		if oCreate.allowed {
			if ids := securityACLSearchIDs(t, odooAdminCall, "mail.template", [][]interface{}{
				{"name", "ilike", securityACLPrefix},
			}); len(ids) == 0 {
				t.Errorf("reference editor create reported success but no %s template is readable", securityACLPrefix)
			}
		}
		if gCreate.allowed && len(securityACLSearchIDs(t, godoAdminCall, "mail.template", [][]interface{}{
			{"name", "ilike", securityACLPrefix},
		})) == 0 {
			t.Errorf("godo editor create reported success but no %s template is readable", securityACLPrefix)
		}
	})
}

// SEC-001b: shared ir.model.access differential
//
// TECH-001a found that over JSON-RPC godo REFUSES a restricted salesman's
// search_read on ir.attachment in cases where the reference ALLOWS it, because
// godo's JSON-RPC dispatcher requires the caller's read ACL on the model itself
// (backend/internal/api/jsonrpc/model_service.go) while the reference delegates
// to the owning record. SEC-001b asks whether that is systemic: godo seeds far
// fewer ir.model.access rows than the reference on many shared models. This leg
// reuses the salesman TestSecurityACLDifferential already builds and asks it to
// read one admin-owned record of each shared model below; the two measured
// outcomes are compared with the harness equivalence helper. A difference is
// RECORDED, not asserted equal. A case where godo exposes a record the reference
// hides is reported as a security finding because that is the dangerous
// direction.

// sharedModelReadSpec is one shared model probed by SEC-001b. values builds the
// admin-owned record the restricted user reads. The payload uses only fields
// both systems require, so the create succeeds on each side.
type sharedModelReadSpec struct {
	model  string
	values func(name, suffix string) map[string]interface{}
}

// sharedModelReadSpecs returns the models probed by SEC-001b, drawn from the
// shared models where godo seeds fewer ir.model.access rows than the reference.
// account.journal, account.payment.term and account.incoterms are readable by
// the reference's salesman groups (base.group_user and
// sales_team.group_sale_salesman) and not by godo's equivalent groups, so they
// should reproduce the ir.attachment mechanism. account.tax is readable by the
// Internal User group on both sides and acts as the control: it shows the
// divergence is not universal.
func sharedModelReadSpecs() []sharedModelReadSpec {
	return []sharedModelReadSpec{
		{
			model: "account.journal",
			values: func(name, suffix string) map[string]interface{} {
				return map[string]interface{}{"name": name, "code": "Z" + suffix[len(suffix)-4:], "type": "general"}
			},
		},
		{
			model: "account.payment.term",
			values: func(name, _ string) map[string]interface{} {
				return map[string]interface{}{"name": name}
			},
		},
		{
			model: "account.incoterms",
			values: func(name, suffix string) map[string]interface{} {
				return map[string]interface{}{"name": name, "code": "Z" + suffix[len(suffix)-2:]}
			},
		},
		{
			model: "account.tax",
			values: func(name, _ string) map[string]interface{} {
				return map[string]interface{}{
					"name": name, "amount": 10.0, "amount_type": "percent", "type_tax_use": "sale",
				}
			},
		},
	}
}

// sharedModelReadObservation reads one record by id through search_read as the
// restricted caller and projects what is observable: whether the record was
// exposed, and the mechanism by which it was decided -- "allowed" (returned to
// the caller), "filtered" (the call succeeded but returned nothing) or
// "refused" (an AccessError). search_read is the same gated RPC TECH-001a used.
func sharedModelReadObservation(t *testing.T, call accessCall, model string, id int64) map[string]interface{} {
	t.Helper()
	result, class := call(t, model, "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", id}},
		[]interface{}{"id"},
	}, nil)
	if class != nil {
		name := class.Name
		if name == "" {
			name = class.Message
		}
		return map[string]interface{}{"exposed": false, "mechanism": "refused", "error": name}
	}
	visible := false
	for _, row := range asMapList(result) {
		if asInt64(row["id"]) == id {
			visible = true
		}
	}
	mechanism := "filtered"
	if visible {
		mechanism = "allowed"
	}
	return map[string]interface{}{"exposed": visible, "mechanism": mechanism}
}

// sharedModelReadVisible reports whether the restricted caller could see the
// record, the dimension the security question is about.
func sharedModelReadVisible(observation map[string]interface{}) bool {
	visible, _ := observation["exposed"].(bool)
	return visible
}

// probeSharedModelReads is SEC-001b. It runs inside TestSecurityACLDifferential's
// salesman subtest so it reuses the restricted user the SEC-001 matrix already
// built, and for each shared model it compares the restricted user's
// search_read against the reference through Compare. Divergences are recorded
// with both measurements; a godo exposure the reference refused fails the test
// because that is the security-relevant direction.
func probeSharedModelReads(t *testing.T, godoAdminCall, odooAdminCall, godoUserCall, odooUserCall accessCall,
	createAs func(*testing.T, accessCall, string, map[string]interface{}) int64,
	gRecords, oRecords map[string][]int64, suffix string) {
	t.Helper()
	for _, spec := range sharedModelReadSpecs() {
		spec := spec
		t.Run("shared-read/"+spec.model, func(t *testing.T) {
			name := securityACLPrefix + " " + spec.model + " " + suffix
			gTarget := createAs(t, godoAdminCall, spec.model, spec.values(name, suffix))
			oTarget := createAs(t, odooAdminCall, spec.model, spec.values(name, suffix))
			gRecords[spec.model] = append(gRecords[spec.model], gTarget)
			oRecords[spec.model] = append(oRecords[spec.model], oTarget)

			gOut := sharedModelReadObservation(t, godoUserCall, spec.model, gTarget)
			oOut := sharedModelReadObservation(t, odooUserCall, spec.model, oTarget)
			t.Logf("SEC-001b shared-model read: model=%s godo=%v reference=%v", spec.model, gOut, oOut)

			if sharedModelReadVisible(gOut) && !sharedModelReadVisible(oOut) {
				t.Errorf("POSSIBLE ACCESS-CONTROL FINDING (SEC-001b): godo is MORE PERMISSIVE than the reference on %s: godo exposed the admin-owned record while the reference did not; godo=%v reference=%v",
					spec.model, gOut, oOut)
			}

			scenario := "restricted-salesman/" + spec.model + "/search_read"
			reference := Observation{Scenario: scenario, Capability: "SEC-001", Operation: "execute_kw", Result: oOut}
			candidate := Observation{Scenario: scenario, Capability: "SEC-001", Operation: "execute_kw", Result: gOut}
			if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
				t.Logf("RECORDED DIVERGENCE (SEC-001b shared-model read): %s; mechanism godo=%v reference=%v; godo=%v reference=%v\n%v",
					scenario, gOut["mechanism"], oOut["mechanism"], gOut, oOut, err)
				return
			}
			t.Logf("equivalent (SEC-001b shared-model read): godo matches the reference for %s (godo=%v reference=%v)", scenario, gOut, oOut)
		})
	}
}

// saleOrderCompositionCases are the decisive seeded orders, in a fixed order so
// the per-case observation is deterministic.
var saleOrderCompositionCases = []string{"own", "other", "unassigned"}

// saleOrderVisibleSet search_reads sale.order as the restricted caller with an
// id-in domain over exactly the seeded ids and reports, per case, whether that
// seeded order came back. Restricting the domain to the seeded ids is what makes
// the result a SET of seeded records rather than a raw count that pre-existing
// orders on either system would move.
func saleOrderVisibleSet(t *testing.T, side string, call accessCall, seeded map[string]int64) map[string]interface{} {
	t.Helper()
	all := make([]int64, 0, len(saleOrderCompositionCases))
	for _, name := range saleOrderCompositionCases {
		all = append(all, seeded[name])
	}
	result, class := call(t, "sale.order", "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "in", int64IDs(all)}},
		[]interface{}{"id"},
	}, nil)
	visible := make(map[string]interface{}, len(saleOrderCompositionCases))
	if class != nil {
		t.Logf("%s: sale.order rule-composition search_read refused: %s", side, accessClassString(class))
		for _, name := range saleOrderCompositionCases {
			visible[name] = false
		}
		return visible
	}
	returned := map[int64]bool{}
	for _, row := range asMapList(result) {
		returned[asInt64(row["id"])] = true
	}
	for _, name := range saleOrderCompositionCases {
		visible[name] = returned[seeded[name]]
	}
	return visible
}

// probeSaleOrderRuleComposition is SEC-002e. It seeds, as ADMIN on each side,
// three ZQ7 sale.order records -- one owned by the restricted salesman, one owned
// by a different user, and one with user_id unset -- then search_reads sale.order
// AS the restricted salesman and compares the SET of seeded ids that come back,
// through the harness equivalence helper. The rules are the ones both sides
// ALREADY carry (this probe changes no ir.rule): the reference composes a GLOBAL
// company rule AND the group 'User: Own Documents Only' rule, godo only the group
// rule. On agreement the equivalence is asserted; a difference is RECORDED as a
// divergence and, separately, a case where godo exposes an order the reference
// hides is failed as the security-relevant direction.
func probeSaleOrderRuleComposition(t *testing.T,
	godoAdminCall, odooAdminCall, godoUserCall, odooUserCall accessCall,
	createAs func(*testing.T, accessCall, string, map[string]interface{}) int64,
	gRecords, oRecords map[string][]int64,
	gPartner, oPartner, gReader, oReader, gOwner, oOwner int64,
	suffix string) {
	t.Helper()
	t.Run("sale_order_rule_composition", func(t *testing.T) {
		seed := func(call accessCall, partner int64, label string, userID interface{}) int64 {
			return createAs(t, call, "sale.order", map[string]interface{}{
				"partner_id": partner,
				"user_id":    userID,
				"origin":     securityACLPrefix + " RuleComposition " + label + " " + suffix,
			})
		}
		gSeeded := map[string]int64{
			"own":        seed(godoAdminCall, gPartner, "own", gReader),
			"other":      seed(godoAdminCall, gPartner, "other", gOwner),
			"unassigned": seed(godoAdminCall, gPartner, "unassigned", false),
		}
		oSeeded := map[string]int64{
			"own":        seed(odooAdminCall, oPartner, "own", oReader),
			"other":      seed(odooAdminCall, oPartner, "other", oOwner),
			"unassigned": seed(odooAdminCall, oPartner, "unassigned", false),
		}
		for _, name := range saleOrderCompositionCases {
			if id := gSeeded[name]; id > 0 {
				gRecords["sale.order"] = append(gRecords["sale.order"], id)
			}
			if id := oSeeded[name]; id > 0 {
				oRecords["sale.order"] = append(oRecords["sale.order"], id)
			}
		}
		t.Logf("SEC-002e seeded cases: godo own=%d other=%d unassigned=%d; reference own=%d other=%d unassigned=%d",
			gSeeded["own"], gSeeded["other"], gSeeded["unassigned"],
			oSeeded["own"], oSeeded["other"], oSeeded["unassigned"])

		gVis := saleOrderVisibleSet(t, "godo", godoUserCall, gSeeded)
		oVis := saleOrderVisibleSet(t, "reference", odooUserCall, oSeeded)
		t.Logf("SEC-002e salesman visible set: godo=%v reference=%v", gVis, oVis)

		// The reference outcome is pinned from the rules both sides already have:
		// the own order passes ('user_id' = user.id) and the unassigned one passes
		// ('user_id' = False), while another user's order passes neither branch.
		wantReference := map[string]interface{}{"own": true, "other": false, "unassigned": true}
		if !reflect.DeepEqual(oVis, wantReference) {
			t.Errorf("SEC-002e pinned reference outcome changed: visible=%v, want %v", oVis, wantReference)
		}

		scenario := "salesman/sale.order/rule-composition/search_read"
		reference := Observation{Scenario: scenario, Capability: "SEC-002", Operation: "execute_kw", Result: oVis}
		candidate := Observation{Scenario: scenario, Capability: "SEC-002", Operation: "execute_kw", Result: gVis}
		if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
			t.Logf("RECORDED DIVERGENCE (SEC-002e sale.order rule composition): %s; godo visible=%v reference visible=%v; the reference additionally ANDs the GLOBAL rule [('company_id','in',company_ids)] that godo has no counterpart for (SEC-004 records godo's narrower default company scope); godo composes (AND of globals) AND (OR of group rules) like the reference, but on this probe the engines disagree\n%v",
				scenario, gVis, oVis, err)
			for _, name := range saleOrderCompositionCases {
				if visible, _ := gVis[name].(bool); visible {
					if refVisible, _ := oVis[name].(bool); !refVisible {
						t.Errorf("POSSIBLE ACCESS-CONTROL FINDING (SEC-002e): godo is MORE PERMISSIVE than the reference on the sale.order %q case: godo exposed the seeded order while the reference hid it; godo=%v reference=%v",
							name, gVis, oVis)
					}
				}
			}
			return
		}
		t.Logf("equivalent (SEC-002e sale.order rule composition): godo visible set matches the reference for the cases probed (godo=%v reference=%v)", gVis, oVis)
	})
}

// ruleComposePrefix names every record TestSecurityACLRuleCompositionDifferential
// creates. The pinned reference is shared by every run, so all of them are
// deleted before the test returns; the rules go before their groups.
const ruleComposePrefix = "ZQ7RuleCompose"

// cleanupRuleCompose removes the ZQ7RuleCompose fixtures on one side in
// dependency order. The ir.rule rows go FIRST: a rule whose group binding is
// dropped becomes group-less, and a group-less rule applies to every user of
// the shared reference, so removing groups before rules would alter concurrent
// differentials. Then the user and its partner, then the groups, then the
// product records.
func cleanupRuleCompose(t *testing.T, call accessCall) {
	t.Helper()
	if ids := securityACLSearchIDs(t, call, "ir.rule", [][]interface{}{
		{"name", "ilike", ruleComposePrefix},
	}); len(ids) > 0 {
		call(t, "ir.rule", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{
		{"login", "ilike", ruleComposePrefix},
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
	if ids := securityACLSearchIDs(t, call, "res.groups", [][]interface{}{
		{"name", "ilike", ruleComposePrefix},
	}); len(ids) > 0 {
		call(t, "res.groups", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	for _, model := range []string{"product.product", "product.template"} {
		if ids := securityACLSearchIDs(t, call, model, [][]interface{}{
			{"name", "ilike", ruleComposePrefix},
		}); len(ids) > 0 {
			call(t, model, "unlink", []interface{}{int64IDs(ids)}, nil)
		}
	}
	if ids := uniqueIDs(partners); len(ids) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	if ids := securityACLSearchIDs(t, call, "res.partner", [][]interface{}{
		{"name", "ilike", ruleComposePrefix},
	}); len(ids) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
}

// TestSecurityACLRuleCompositionDifferential makes record-rule OR composition
// observable on BOTH sides, the leg the SEC-002 follow-up audit found no probe
// could reach. It creates its own fixtures -- two group-bound ir.rule rows on
// one model whose domains admit DISJOINT slices of its own records -- and reads
// as a user holding both groups. Exactly the union must be visible: a composer
// that drops a rule, ANDs instead of ORs, or admits a record neither rule allows
// fails the test. Both rules are bound to ZQ7 groups only, so they constrain
// only this test's user; no global (group-less) rule is created, because one
// would change every other run's reads on the shared reference.
func TestSecurityACLRuleCompositionDifferential(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping record-rule composition differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	godoAdmin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	godoAdminUID := godoAdmin.UserID
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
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

	// Remove leftovers before seeding, and register a best-effort teardown that
	// survives a cancelled test context.
	cleanupRuleCompose(t, godoAdminCall)
	cleanupRuleCompose(t, odooAdminCall)
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		gc := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
				[]interface{}{"godo", godoAdminUID, "admin", model, method, args, emptyIfNil(kwargs)})
		})
		oc := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			return h.rawModelCall(t, refURL+"/jsonrpc", "",
				[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
		})
		cleanupRuleCompose(t, gc)
		cleanupRuleCompose(t, oc)
	})

	// The user must hold an ACL group that grants product.product read on both
	// sides; resolve it from the seeded ACLs exactly as the other differentials
	// do rather than hardcoding an id.
	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolve ACL roles: %v", err)
	}
	userRole := roles[0]
	if userRole.key != "user" {
		t.Fatalf("resolveACLRoles first role = %q, want \"user\"", userRole.key)
	}

	modelID := func(t *testing.T, side string, call accessCall, model string) int64 {
		t.Helper()
		result, class := call(t, "ir.model", "search_read",
			[]interface{}{[]interface{}{[]interface{}{"model", "=", model}}},
			map[string]interface{}{"fields": []interface{}{"id"}})
		if class != nil {
			t.Fatalf("%s ir.model search_read %s: %s %s", side, model, class.Name, class.Message)
		}
		rows := asMapList(result)
		if len(rows) != 1 {
			t.Fatalf("%s ir.model rows for %s = %d, want 1", side, model, len(rows))
		}
		id := asInt64(rows[0]["id"])
		if id == 0 {
			t.Fatalf("%s ir.model id for %s is zero", side, model)
		}
		return id
	}
	gModelID := modelID(t, "godo", godoAdminCall, "product.product")
	oModelID := modelID(t, "reference", odooAdminCall, "product.product")

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-Compose-pass-1"
	alphaName := ruleComposePrefix + " alpha " + suffix
	betaName := ruleComposePrefix + " beta " + suffix
	gammaName := ruleComposePrefix + " gamma " + suffix

	createGroup := func(t *testing.T, side string, call accessCall, name string) int64 {
		t.Helper()
		result, class := call(t, "res.groups", "create", []interface{}{map[string]interface{}{"name": name}}, nil)
		if class != nil {
			t.Fatalf("%s res.groups create %q refused: %s %s", side, name, class.Name, class.Message)
		}
		id := firstID(result)
		if id == 0 {
			t.Fatalf("%s res.groups create %q returned no id", side, name)
		}
		return id
	}
	createUser := func(t *testing.T, side string, call accessCall, groupIDs []int64) int64 {
		t.Helper()
		result, class := call(t, "res.users", "create", []interface{}{map[string]interface{}{
			"name":      ruleComposePrefix + " User " + suffix,
			"login":     ruleComposePrefix + "." + side + "." + suffix + "@example.test",
			"password":  password,
			"active":    true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(groupIDs)}},
		}}, nil)
		if class != nil {
			t.Fatalf("%s res.users create refused: %s %s", side, class.Name, class.Message)
		}
		id := firstID(result)
		if id == 0 {
			t.Fatalf("%s res.users create returned no id", side)
		}
		return id
	}
	createProduct := func(t *testing.T, side string, call accessCall, name string) int64 {
		t.Helper()
		result, class := call(t, "product.product", "create", []interface{}{map[string]interface{}{"name": name}}, nil)
		if class != nil {
			t.Fatalf("%s product.product create %q refused: %s %s", side, name, class.Name, class.Message)
		}
		id := firstID(result)
		if id == 0 {
			t.Fatalf("%s product.product create %q returned no id", side, name)
		}
		return id
	}
	createRule := func(t *testing.T, side string, call accessCall, modelID, groupID int64, name, domain string) int64 {
		t.Helper()
		values := map[string]interface{}{
			"name": name, "model_id": modelID, "domain_force": domain,
			"active": true, "global": false,
		}
		if side == "godo" {
			// godo stores ir.rule.groups as a PostgreSQL integer[] column and
			// the admin UI writes it as the array text form.
			values["groups"] = "{" + strconv.FormatInt(groupID, 10) + "}"
		} else {
			values["groups"] = []interface{}{[]interface{}{6, 0, []interface{}{groupID}}}
		}
		result, class := call(t, "ir.rule", "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s ir.rule create %q refused: %s %s", side, name, class.Name, class.Message)
		}
		id := firstID(result)
		if id == 0 {
			t.Fatalf("%s ir.rule create %q returned no id", side, name)
		}
		return id
	}
	domainJSON := func(t *testing.T, name string) string {
		t.Helper()
		domain := []interface{}{[]interface{}{"name", "=", name}}
		encoded, err := json.Marshal(domain)
		if err != nil {
			t.Fatalf("encode rule domain: %v", err)
		}
		return string(encoded)
	}
	visibleIDs := func(t *testing.T, side string, call accessCall, ids []int64) map[int64]bool {
		t.Helper()
		result, class := call(t, "product.product", "search_read",
			[]interface{}{[]interface{}{[]interface{}{"id", "in", int64IDs(ids)}}, []interface{}{"id"}}, nil)
		if class != nil {
			t.Fatalf("%s product.product search_read as the composer user refused: %s %s", side, class.Name, class.Message)
		}
		seen := map[int64]bool{}
		for _, row := range asRecordList(t, side+" composer search_read", result) {
			seen[asInt64(row["id"])] = true
		}
		return seen
	}
	labelsOf := func(seen map[int64]bool, alpha, beta, gamma int64) map[string]bool {
		out := map[string]bool{}
		if seen[alpha] {
			out["alpha"] = true
		}
		if seen[beta] {
			out["beta"] = true
		}
		if seen[gamma] {
			out["gamma"] = true
		}
		return out
	}

	// Fixtures: two groups, one user holding both plus the ACL group, and three
	// products whose names the two rules admit disjointly.
	gGroupA := createGroup(t, "godo", godoAdminCall, ruleComposePrefix+" A "+suffix)
	gGroupB := createGroup(t, "godo", godoAdminCall, ruleComposePrefix+" B "+suffix)
	oGroupA := createGroup(t, "reference", odooAdminCall, ruleComposePrefix+" A "+suffix)
	oGroupB := createGroup(t, "reference", odooAdminCall, ruleComposePrefix+" B "+suffix)

	createUser(t, "godo", godoAdminCall, []int64{userRole.godoGroups[0], gGroupA, gGroupB})
	createUser(t, "reference", odooAdminCall, []int64{userRole.odooGroups[0], oGroupA, oGroupB})

	gAlpha := createProduct(t, "godo", godoAdminCall, alphaName)
	gBeta := createProduct(t, "godo", godoAdminCall, betaName)
	gGamma := createProduct(t, "godo", godoAdminCall, gammaName)
	oAlpha := createProduct(t, "reference", odooAdminCall, alphaName)
	oBeta := createProduct(t, "reference", odooAdminCall, betaName)
	oGamma := createProduct(t, "reference", odooAdminCall, gammaName)

	// Log in as the ZQ7 user on each side.
	godoSession := &GodoAdapter{BaseURL: godoURL}
	godoLogin, err := godoSession.Login(ctx, ruleComposePrefix+".godo."+suffix+"@example.test", password)
	if err != nil {
		t.Fatalf("godo login as composition user: %v", err)
	}
	odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := odooSession.Authenticate(ctx, ruleComposePrefix+".reference."+suffix+"@example.test", password); err != nil {
		t.Fatalf("reference login as composition user: %v", err)
	}
	godoUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
			[]interface{}{"godo", godoLogin.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooUserCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
	})

	// Control: with no ZQ7 rule on product.product, the user sees all three, so
	// a hidden slice after the rules are added is composition and not an ACL.
	allThree := map[string]bool{"alpha": true, "beta": true, "gamma": true}
	gControl := labelsOf(visibleIDs(t, "godo", godoUserCall, []int64{gAlpha, gBeta, gGamma}), gAlpha, gBeta, gGamma)
	oControl := labelsOf(visibleIDs(t, "reference", odooUserCall, []int64{oAlpha, oBeta, oGamma}), oAlpha, oBeta, oGamma)
	if !reflect.DeepEqual(gControl, allThree) {
		t.Errorf("godo control (no ZQ7 rule) visible set = %v, want all three %v; the composition probe cannot be read", gControl, allThree)
	}
	if !reflect.DeepEqual(oControl, allThree) {
		t.Errorf("reference control (no ZQ7 rule) visible set = %v, want all three %v; the composition probe cannot be read", oControl, allThree)
	}
	t.Logf("SEC-002f control before rules: godo=%v reference=%v", gControl, oControl)

	// Two non-subsumed rules with DISJOINT slices: A admits alpha, B admits beta.
	createRule(t, "godo", godoAdminCall, gModelID, gGroupA, ruleComposePrefix+" A rule "+suffix, domainJSON(t, alphaName))
	createRule(t, "godo", godoAdminCall, gModelID, gGroupB, ruleComposePrefix+" B rule "+suffix, domainJSON(t, betaName))
	createRule(t, "reference", odooAdminCall, oModelID, oGroupA, ruleComposePrefix+" A rule "+suffix, domainJSON(t, alphaName))
	createRule(t, "reference", odooAdminCall, oModelID, oGroupB, ruleComposePrefix+" B rule "+suffix, domainJSON(t, betaName))

	gSeen := visibleIDs(t, "godo", godoUserCall, []int64{gAlpha, gBeta, gGamma})
	oSeen := visibleIDs(t, "reference", odooUserCall, []int64{oAlpha, oBeta, oGamma})
	gLabels := labelsOf(gSeen, gAlpha, gBeta, gGamma)
	oLabels := labelsOf(oSeen, oAlpha, oBeta, oGamma)
	t.Logf("SEC-002f composed visible set: godo=%v reference=%v", gLabels, oLabels)

	// Exactly alpha plus beta: this is OR composition. It fails if either rule
	// is dropped, if the two are ANDed instead of ORed, or if gamma leaks.
	want := map[string]bool{"alpha": true, "beta": true}
	if !reflect.DeepEqual(gLabels, want) {
		t.Errorf("godo visible set = %v, want %v: OR composition of two non-subsumed group rules must show both slices and nothing else", gLabels, want)
	}
	if !reflect.DeepEqual(oLabels, want) {
		t.Errorf("reference visible set = %v, want %v: the pinned reference ORs the two applicable group rules", oLabels, want)
	}
	if !reflect.DeepEqual(gLabels, oLabels) {
		t.Errorf("record-rule composition divergence: godo visible=%v reference visible=%v", gLabels, oLabels)
	}
	if gLabels["gamma"] {
		t.Errorf("godo leaked gamma: a product NEITHER group rule admits is visible, so the composer returned more than the union")
	}
	if oLabels["gamma"] {
		t.Errorf("reference leaked gamma: a product NEITHER group rule admits is visible")
	}

	// Teardown, reference-blocking rows first, then prove no ZQ7 ir.rule remains.
	cleanupRuleCompose(t, godoAdminCall)
	cleanupRuleCompose(t, odooAdminCall)
	for _, side := range []struct {
		name string
		call accessCall
	}{{"godo", godoAdminCall}, {"reference", odooAdminCall}} {
		if ids := securityACLSearchIDs(t, side.call, "ir.rule", [][]interface{}{
			{"name", "ilike", ruleComposePrefix},
		}); len(ids) != 0 {
			t.Errorf("ZQ7RuleCompose ir.rule rows remain on %s after teardown: %v", side.name, ids)
		}
	}
}
