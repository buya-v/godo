package compatdiff

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Differential coverage for RPC-001's open `store` defect: fields_get reported
// store=False for nearly every non-computed field because every registry
// NewField call passed the 6th argument as false. This test compares the store
// flag for every field both systems define on the models covered so far (the
// second slice: CRM, product and UTM; the third slice: res.partner's base
// neighbours res.company, res.country, res.country.state, res.currency,
// res.lang and res.users; the fourth slice: the ir.actions.* models,
// ir.attachment, ir.config_parameter, ir.cron, ir.ui.menu and ir.sequence; the
// fifth slice: the base/security/system models ir.model, ir.model.fields,
// ir.model.access, res.groups, ir.model.data and ir.module.module), and
// records the handful of deliberate divergences where godo keeps a stored
// column the reference exposes as a related/computed field with store=False.
// The reference values were measured live on the pinned reference (2026-09-14)
// before the map below was written.
//
// SEC-003a extends this differential with a `field_level_gating` subtest: the
// same fields_get call now also asks for the reference's `groups` attribute.
// The metadata half is read-only; the behavioural half creates short-lived
// ZQ7SecAcl users through resolveACLRoles (reused unchanged from SEC-001b) and
// deletes them, so the store comparison itself still creates nothing.
func TestDifferentialFieldsGetStore(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping fields_get store differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// crm.activity, crm.activity.type, product.uom and product.uom.categ are not
	// compared here: the pinned reference does not define them (Odoo 18 has no
	// crm.activity models and renamed the uom models to uom.uom / uom.category),
	// so there is nothing to compare against. TestFieldsGetStoredFieldsHaveColumns
	// below still checks every stored flag they report against the schema.
	for _, tc := range []struct {
		model       string
		divergences map[string]divergence
	}{
		{"res.partner", map[string]divergence{
			"opportunity_count": {godo: true, ref: false, reason: "reference computes it (unstored)"},
		}},
		{"product.product", map[string]divergence{
			"name":             {godo: true, ref: false, reason: "reference related to product_tmpl_id.name"},
			"description":      {godo: true, ref: false, reason: "reference related to product_tmpl_id.description"},
			"description_sale": {godo: true, ref: false, reason: "reference related to product_tmpl_id.description_sale"},
			"categ_id":         {godo: true, ref: false, reason: "reference related to product_tmpl_id.categ_id"},
			"list_price":       {godo: true, ref: false, reason: "reference related to product_tmpl_id.list_price"},
			"uom_id":           {godo: true, ref: false, reason: "reference related to product_tmpl_id.uom_id"},
			"type":             {godo: true, ref: false, reason: "reference related to product_tmpl_id.type"},
			"is_storable":      {godo: true, ref: false, reason: "reference related to product_tmpl_id.is_storable"},
			"sale_ok":          {godo: true, ref: false, reason: "reference related to product_tmpl_id.sale_ok"},
			"purchase_ok":      {godo: true, ref: false, reason: "reference related to product_tmpl_id.purchase_ok"},
		}},
		{"crm.tag", nil},
		{"ir.rule", nil},
		{"crm.lead", map[string]divergence{
			"day_open":     {godo: false, ref: true, reason: "godo computes it per record; reference stores the compute"},
			"day_close":    {godo: false, ref: true, reason: "godo computes it per record; reference stores the compute"},
			"tag_ids":      {godo: false, ref: true, reason: "godo leaves the many2many store flag declared; the reference reports its relation table as stored"},
			"activity_ids": {godo: false, ref: true, reason: "godo leaves the one2many store flag declared; the reference reports the inverse as stored"},
		}},
		{"crm.stage", nil},
		{"crm.team", map[string]divergence{
			"alias_email": {godo: true, ref: false, reason: "reference computes it from alias_name/alias_domain (unstored)"},
		}},
		{"crm.lost.reason", nil},
		{"product.category", map[string]divergence{
			"child_id":      {godo: false, ref: true, reason: "godo leaves the one2many store flag declared; the reference reports the inverse as stored"},
			"complete_name": {godo: false, ref: true, reason: "godo computes it per record; reference stores the compute"},
		}},
		{"utm.campaign", nil},
		{"utm.medium", nil},
		{"utm.source", nil},
		// Third slice: the base models declared alongside res.partner. Every one
		// of these exists in the pinned reference, so none is skipped.
		{"res.company", map[string]divergence{
			"company_registry": {godo: true, ref: false, reason: "reference related to partner_id.company_registry"},
			"logo":             {godo: true, ref: false, reason: "reference related to partner_id.image_1920"},
			"vat":              {godo: true, ref: false, reason: "reference related to partner_id.vat"},
			"website":          {godo: true, ref: false, reason: "reference related to partner_id.website"},
		}},
		{"res.country", nil},
		{"res.country.state", nil},
		{"res.currency", nil},
		{"res.lang", nil},
		{"res.users", map[string]divergence{
			"email":     {godo: true, ref: false, reason: "reference related to partner_id.email (res.users _inherits res.partner)"},
			"groups_id": {godo: false, ref: true, reason: "godo leaves the many2many store flag declared; the reference reports its relation table as stored"},
			"lang":      {godo: true, ref: false, reason: "reference related to partner_id.lang (res.users _inherits res.partner)"},
			"name":      {godo: true, ref: false, reason: "reference related to partner_id.name (res.users _inherits res.partner)"},
			"password":  {godo: true, ref: false, reason: "reference computes it (compute='_compute_password') with store=False"},
		}},
		// Fourth slice: ir.actions.*, ir.attachment, ir.config_parameter,
		// ir.cron, ir.ui.menu and ir.sequence. ir.actions.url is absent from the
		// pinned reference (Odoo 18 names the model ir.actions.act_url), so it is
		// left out of this table entirely rather than skipped at run time;
		// TestFieldsGetStoredFieldsHaveColumns below still checks its flags
		// against the schema.
		{"ir.actions.act_window", nil},
		{"ir.actions.report", map[string]divergence{
			"groups_id": {godo: false, ref: true, reason: "godo leaves the many2many store flag declared; the reference reports its relation table as stored"},
		}},
		{"ir.actions.server", nil},
		{"ir.attachment", map[string]divergence{
			"datas": {godo: true, ref: false, reason: "godo stores the content in a column; the reference computes datas unstored from the filestore"},
		}},
		{"ir.config_parameter", nil},
		{"ir.cron", map[string]divergence{
			"code":       {godo: true, ref: false, reason: "reference related to ir_actions_server_id.code"},
			"model_id":   {godo: true, ref: false, reason: "reference related to ir_actions_server_id.model_id"},
			"model_name": {godo: true, ref: false, reason: "reference related to ir_actions_server_id.model_name"},
			"name":       {godo: true, ref: false, reason: "reference related to ir_actions_server_id.name"},
		}},
		{"ir.ui.menu", map[string]divergence{
			"groups_id": {godo: false, ref: true, reason: "godo leaves the many2many store flag declared; the reference reports its relation table as stored"},
		}},
		{"ir.sequence", nil},
		{"ir.sequence.date_range", nil},
		// Fifth slice: the base/security/system models. ir.module.dependency,
		// ir.model.fields.access, ir.workflow, ir.workflow.state and
		// ir.workflow.transition are absent from the pinned reference (Odoo 18
		// keeps no such models), so they are left out of this table entirely
		// rather than skipped at run time; TestFieldsGetStoredFieldsHaveColumns
		// below still checks their flags against the schema.
		{"ir.model", nil},
		{"ir.model.fields", nil},
		{"ir.model.access", nil},
		{"res.groups", nil},
		{"ir.model.data", nil},
		{"ir.module.module", map[string]divergence{
			"installed_version": {godo: true, ref: false, reason: "godo keeps it in a column; the reference exposes installed_version unstored"},
		}},
	} {
		t.Run(tc.model, func(t *testing.T) {
			refStore, err := referenceFieldStore(ctx, h, tc.model)
			if err != nil {
				t.Skipf("reference database %q has no %s model: %v", refDB, tc.model, err)
			}
			godoStore, err := godoFieldStore(ctx, h, t, tc.model)
			if err != nil {
				t.Fatalf("godo fields_get(%s, store): %v", tc.model, err)
			}

			shared := 0
			recorded := 0
			var mismatches []string
			for field, store := range godoStore {
				refValue, ok := refStore[field]
				if !ok {
					continue // the reference does not define this field
				}
				shared++
				if store == refValue {
					continue
				}
				div, recordedHere := tc.divergences[field]
				if !recordedHere {
					mismatches = append(mismatches, fmt.Sprintf(
						"%s: godo store=%t reference store=%t (not a recorded divergence)", field, store, refValue))
					continue
				}
				recorded++
				if store != div.godo || refValue != div.ref {
					mismatches = append(mismatches, fmt.Sprintf(
						"%s: recorded divergence godo=%t reference=%t but observed godo=%t reference=%t",
						field, div.godo, div.ref, store, refValue))
					continue
				}
				t.Logf("recorded divergence: %s.%s godo store=%t reference store=%t (%s)",
					tc.model, field, store, refValue, div.reason)
			}

			if len(mismatches) > 0 {
				sort.Strings(mismatches)
				t.Errorf("fields_get store mismatch on %s (%d of %d shared fields):\n  %s",
					tc.model, len(mismatches), shared, joinLines(mismatches))
			}
			if len(tc.divergences) != recorded {
				t.Errorf("%s: recorded %d divergences but observed %d; update the recorded-divergence list",
					tc.model, len(tc.divergences), recorded)
			}
			t.Logf("equivalent: %s store compared for %d shared fields, %d recorded divergences",
				tc.model, shared, recorded)
		})
	}

	t.Run("field_level_gating", func(t *testing.T) {
		fieldLevelGatingDifferential(t, h, refURL, godoURL, refDB)
	})
}

// SEC-003a: record the field-level access divergence. The reference advertises
// a `groups` attribute on fields_get naming the group that gates a field; godo
// emits no `groups` key at all (model_service.go's fields_get case) and models
// field access with ir.model.fields.access, a godo-only model the reference
// does not declare, which currently holds zero rows, so no field-level gating
// is configured on godo either. The mechanism and the advertisement both
// differ, and this subtest records both.
//
// The metadata half compares, for the fields BOTH sides declare on res.partner
// and sale.order, whether the reference reports a gate and whether godo does,
// and pins the reference's model-wide gated-field counts plus the
// reference-gated shared fields. The behavioural half reads the same fields as
// the restricted users resolveACLRoles already builds (reused unchanged from
// SEC-001b, no new fixture) and pins godo's response; every ZQ7SecAcl user it
// creates is deleted before the test returns.
//
// SEC-003b (2026-09-20) scopes the divergence across seven major shared models
// (res.partner, crm.lead, product.product, sale.order, res.users, project.task
// and account.move) instead of only res.partner and sale.order: it re-derives
// the exposed set -- every reference-gated field godo also declares -- and pins
// the full list in exposedGates, so a later exposure fails the test. The
// behavioural half then reads each exposed field as every resolveACLRoles role
// and records which of them godo reaches. No production code, no new fixture
// and no new file; the product and crm.lead probe records are ZQ7SecAcl-named
// and removed by the existing deferred cleanupSecurityACLRecords.
func fieldLevelGatingDifferential(t *testing.T, h *diffHarness, refURL, godoURL, refDB string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	prevCtx := h.ctx
	h.ctx = ctx
	defer func() { h.ctx = prevCtx }()

	// --- metadata half: fields_get(attributes=["groups"]) ------------------
	// SEC-003b scopes the divergence SEC-003a found. It re-derives, across the
	// seven major shared models below, every field the reference gates by group
	// and godo serves ungated. refGatedTotal is every field the reference
	// gates; refGatedShared is the subset of those godo also declares (the only
	// fields a shared-field comparison can see, i.e. the exposed set). godo
	// advertises no gating at all, so godoGatedAny must stay 0 for every model.
	// exposedGates is the recorded divergence: the full exposed list with each
	// field's reference gate. A new exposure -- a shared field the reference
	// starts gating, or a gated reference field godo starts declaring -- lands
	// in the computed set and no longer matches exposedGates, so the test fails
	// instead of passing unnoticed.
	type gateRecord struct {
		refGatedTotal  int
		sharedFields   int
		refGatedShared []string
		examples       map[string]string // reference-gated field -> group xmlid the reference names
	}
	records := map[string]gateRecord{
		// res.partner and sale.order keep SEC-003a's measured values.
		"res.partner": {
			refGatedTotal:  26,
			sharedFields:   28,
			refGatedShared: []string{"opportunity_count"},
			examples: map[string]string{
				"opportunity_count":    "sales_team.group_sale_salesman",
				"message_follower_ids": "base.group_user",
			},
		},
		// SEC-003b added the five models below. The reference gates 17, 13, 26,
		// 19 and 16 fields on them respectively, but all but one are
		// reference-only (godo declares no such field), so the shared gated set
		// is empty on sale.order, res.users, project.task and account.move:
		// the exposure is narrow, not pervasive.
		"crm.lead": {
			refGatedTotal:  17,
			sharedFields:   42,
			refGatedShared: []string{"activity_ids"},
			examples: map[string]string{
				"activity_ids": "base.group_user",
			},
		},
		"product.product": {
			refGatedTotal:  13,
			sharedFields:   20,
			refGatedShared: []string{"standard_price"},
			examples: map[string]string{
				"standard_price": "base.group_user",
			},
		},
		"sale.order": {
			refGatedTotal:  18,
			sharedFields:   22,
			refGatedShared: nil,
			examples: map[string]string{
				"activity_ids":   "base.group_user",
				"activity_state": "base.group_user",
			},
		},
		"res.users": {
			refGatedTotal:  26,
			sharedFields:   14,
			refGatedShared: nil,
			examples:       map[string]string{},
		},
		"project.task": {
			refGatedTotal:  19,
			sharedFields:   18,
			refGatedShared: nil,
			examples:       map[string]string{},
		},
		"account.move": {
			refGatedTotal:  16,
			sharedFields:   20,
			refGatedShared: nil,
			examples:       map[string]string{},
		},
	}
	// exposedGates is the SEC-003b recorded divergence: every shared field the
	// reference gates and godo serves ungated, with the reference's gate.
	exposedGates := map[string]string{
		"res.partner.opportunity_count":  "sales_team.group_sale_salesman",
		"crm.lead.activity_ids":          "base.group_user",
		"product.product.standard_price": "base.group_user",
	}
	modelOrder := []string{"res.partner", "crm.lead", "product.product", "sale.order", "res.users", "project.task", "account.move"}
	observedExposed := map[string]string{}
	sharedTotal := 0
	for _, model := range modelOrder {
		want := records[model]
		ref, err := referenceFieldAttrs(ctx, h.odoo, model, []interface{}{"groups"})
		if err != nil {
			t.Fatalf("reference fields_get(%s, groups): %v", model, err)
		}
		godo, err := godoFieldAttrs(ctx, h, t, model, []interface{}{"groups"})
		if err != nil {
			t.Fatalf("godo fields_get(%s, groups): %v", model, err)
		}

		refGatedTotal, godoGatedAny := 0, 0
		for _, meta := range ref {
			if _, ok := meta["groups"]; ok {
				refGatedTotal++
			}
		}
		for _, meta := range godo {
			if _, ok := meta["groups"]; ok {
				godoGatedAny++
			}
		}
		shared := 0
		var refGatedShared []string
		for field, refMeta := range ref {
			if _, ok := godo[field]; !ok {
				continue
			}
			shared++
			if _, ok := refMeta["groups"]; ok {
				refGatedShared = append(refGatedShared, field)
				observedExposed[model+"."+field] = stringAttr(refMeta["groups"])
			}
		}
		sort.Strings(refGatedShared)
		sharedTotal += shared

		if godoGatedAny != 0 {
			t.Errorf("godo fields_get(%s, groups) reports a groups gate on %d fields; godo advertises no field-level gating (ir.model.fields.access holds no rows)", model, godoGatedAny)
		}
		if refGatedTotal != want.refGatedTotal {
			t.Errorf("reference %s reference-gated field count = %d, want recorded %d; re-measure and update SEC-003b", model, refGatedTotal, want.refGatedTotal)
		}
		if shared != want.sharedFields {
			t.Errorf("shared fields on %s = %d, want recorded %d; re-measure SEC-003b", model, shared, want.sharedFields)
		}
		if fmt.Sprint(refGatedShared) != fmt.Sprint(want.refGatedShared) {
			t.Errorf("reference-gated shared fields on %s = %v, want recorded %v", model, refGatedShared, want.refGatedShared)
		}
		exampleFields := make([]string, 0, len(want.examples))
		for field := range want.examples {
			exampleFields = append(exampleFields, field)
		}
		sort.Strings(exampleFields)
		for _, field := range exampleFields {
			meta, ok := ref[field]
			if !ok {
				t.Errorf("reference no longer declares %s.%s; SEC-003a/SEC-003b named it as a reference-gated example", model, field)
				continue
			}
			if got := stringAttr(meta["groups"]); got != want.examples[field] {
				t.Errorf("reference %s.%s groups=%q, want recorded %q", model, field, got, want.examples[field])
			}
			t.Logf("SEC-003a/SEC-003b example: reference %s.%s gated to %s; godo reports no groups key for it", model, field, want.examples[field])
		}
		t.Logf("SEC-003b recorded divergence: %s reference reports groups on %d fields (%d of %d shared fields reference-gated: %v); godo reports groups on %d fields",
			model, refGatedTotal, len(refGatedShared), shared, refGatedShared, godoGatedAny)
	}
	for key, gate := range exposedGates {
		got, ok := observedExposed[key]
		if !ok {
			t.Errorf("SEC-003b recorded exposed field %s is no longer reference-gated (observed exposed set %v)", key, observedExposed)
			continue
		}
		if got != gate {
			t.Errorf("SEC-003b exposed field %s reference gate = %q, want recorded %q", key, got, gate)
		}
		t.Logf("SEC-003b exposed: reference gates %s to %s; godo reports no groups key and serves it ungated", key, gate)
	}
	for key, gate := range observedExposed {
		if _, ok := exposedGates[key]; !ok {
			t.Errorf("SEC-003b NEW EXPOSURE: %s is reference-gated (%q) and godo declares it, but it is not in the recorded exposed list; re-measure and extend SEC-003b", key, gate)
		}
	}
	t.Logf("SEC-003b: %d shared fields examined across %d models; %d exposed (reference-gated, godo-ungated): %v",
		sharedTotal, len(modelOrder), len(observedExposed), observedExposed)

	// --- behavioural half --------------------------------------------------
	adminLogin, err := h.godo.Login(ctx, "admin", "admin")
	if err != nil {
		t.Fatalf("godo admin login for the field-gating probe: %v", err)
	}
	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", adminLogin.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolve ACL groups for the field-gating probe: %v", err)
	}
	cleanupSecurityACLRecords(t, godoAdminCall)
	cleanupSecurityACLRecords(t, odooAdminCall)
	defer func() {
		cleanupSecurityACLRecords(t, godoAdminCall)
		cleanupSecurityACLRecords(t, odooAdminCall)
	}()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-Sec003a-pass-1"
	createAs := func(call accessCall, model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := call(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("%s.create as admin refused: %s %s", model, class.Name, class.Message)
		}
		return firstID(result)
	}
	partnerOf := func(call accessCall, uid int64) int64 {
		t.Helper()
		result, class := call(t, "res.users", "read", []interface{}{int64IDs([]int64{uid}), []interface{}{"partner_id"}}, nil)
		if class != nil {
			t.Fatalf("res.users.read(partner_id) as admin: %s %s", class.Name, class.Message)
		}
		rows := asMapList(result)
		if len(rows) != 1 {
			t.Fatalf("res.users.read(partner_id) returned %d rows, want 1", len(rows))
		}
		id, ok := relationID(rows[0]["partner_id"])
		if !ok || id == 0 {
			t.Fatalf("res.users partner_id is not a relation id: %v", rows[0]["partner_id"])
		}
		return id
	}

	type roleSession struct {
		godo, odoo               accessCall
		godoPartner, odooPartner int64
		godoUID, odooUID         int64
	}
	sessions := map[string]*roleSession{}
	for _, role := range roles {
		login := fmt.Sprintf("%s.%s.%s@example.test", securityACLPrefix, role.key, suffix)
		gUser := createAs(godoAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " " + role.key, "login": login, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.godoGroups)}},
		})
		oUser := createAs(odooAdminCall, "res.users", map[string]interface{}{
			"name": securityACLPrefix + " " + role.key, "login": login, "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(role.odooGroups)}},
		})
		godoSession := &GodoAdapter{BaseURL: godoURL}
		godoLogin, err := godoSession.Login(ctx, login, password)
		if err != nil {
			t.Fatalf("godo login as %s: %v", role.key, err)
		}
		odooSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
		if _, err := odooSession.Authenticate(ctx, login, password); err != nil {
			t.Fatalf("reference login as %s: %v", role.key, err)
		}
		roleGodoPartner := partnerOf(godoAdminCall, gUser)
		roleOdooPartner := partnerOf(odooAdminCall, oUser)
		sessions[role.key] = &roleSession{
			godo: accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
				t.Helper()
				return h.rawModelCall(t, godoURL+"/jsonrpc", godoSession.Token,
					[]interface{}{"godo", godoLogin.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
			}),
			odoo: accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
				t.Helper()
				return h.rawModelCall(t, refURL+"/jsonrpc", "",
					[]interface{}{refDB, odooSession.UID, password, model, method, args, emptyIfNil(kwargs)})
			}),
			godoPartner: roleGodoPartner,
			odooPartner: roleOdooPartner,
			godoUID:     gUser,
			odooUID:     oUser,
		}
	}

	// Expectations measured live on the pinned reference (2026-09-20): the
	// base.group_user-only user is refused opportunity_count (gated to
	// sales_team.group_sale_salesman) and credit (gated to the account groups);
	// the salesman, who holds base.group_user and group_sale_salesman, gets
	// opportunity_count and message_follower_ids but is refused credit.
	type gateProbe struct {
		role, field string
		refReturns  bool
		godoReturns bool
	}
	probes := []gateProbe{
		{"salesman", "opportunity_count", true, true},
		{"salesman", "message_follower_ids", true, false},
		{"salesman", "credit", false, false},
		{"user", "opportunity_count", false, true},
		{"user", "message_follower_ids", true, false},
	}
	returned := func(result interface{}, class *rpcErrorClass, field string) bool {
		if class != nil {
			return false
		}
		rows := asMapList(result)
		if len(rows) == 0 {
			return false
		}
		_, ok := rows[0][field]
		return ok
	}
	for _, probe := range probes {
		session := sessions[probe.role]
		if session == nil {
			t.Fatalf("role %q was not resolved by resolveACLRoles", probe.role)
		}
		gRes, gClass := session.godo(t, "res.partner", "read",
			[]interface{}{int64IDs([]int64{session.godoPartner}), []interface{}{probe.field}}, nil)
		oRes, oClass := session.odoo(t, "res.partner", "read",
			[]interface{}{int64IDs([]int64{session.odooPartner}), []interface{}{probe.field}}, nil)
		gReturns := returned(gRes, gClass, probe.field)
		oReturns := returned(oRes, oClass, probe.field)

		if oReturns != probe.refReturns {
			t.Errorf("SEC-003a drift: reference res.partner.%s returned to the %s role = %t, want recorded %t (class=%s)",
				probe.field, probe.role, oReturns, probe.refReturns, accessClassString(oClass))
		}
		if !probe.refReturns && oClass != nil && oClass.Name != accessErrorClass {
			t.Errorf("reference res.partner.%s refusal for the %s role is %q, want %s",
				probe.field, probe.role, oClass.Name, accessErrorClass)
		}
		if gReturns != probe.godoReturns {
			t.Errorf("SEC-003a drift: godo res.partner.%s returned to the %s role = %t, want recorded %t (class=%s)",
				probe.field, probe.role, gReturns, probe.godoReturns, accessClassString(gClass))
		}
		switch {
		case gReturns && !oReturns:
			t.Logf("SECURITY-RELEVANT DIVERGENCE (SEC-003a): godo returns res.partner.%s to the %s role while the reference WITHHOLDS it (godo class=%s, reference class=%s)",
				probe.field, probe.role, accessClassString(gClass), accessClassString(oClass))
		case gReturns == oReturns:
			t.Logf("SEC-003a equivalent behaviour: res.partner.%s returned=%t to the %s role on both sides; the gate is not exercised by this user",
				probe.field, gReturns, probe.role)
		default:
			t.Logf("SEC-003a godo stricter (not security-relevant): godo withholds res.partner.%s from the %s role (godo class=%s) while the reference returns it",
				probe.field, probe.role, accessClassString(gClass))
		}
	}

	// --- SEC-003b: reach every exposed field as each role ------------------
	// The three exposed fields live on three models. res.partner is read from
	// the role's own partner; product.product and crm.lead need their own probe
	// records, created as admin and named with the ZQ7SecAcl prefix so the
	// deferred cleanupSecurityACLRecords removes them on both sides.
	//
	// product.product.standard_price is the commercially sensitive one: it is
	// the product COST price and the reference gates it to base.group_user so
	// portal and public users cannot see it. crm.lead.activity_ids is gated to
	// base.group_user too. resolveACLRoles builds only internal roles -- all
	// three carry base.group_user -- and godo has no portal/public/share group
	// (searching res.groups for those names returns none), so no fixture role
	// exercises a base.group_user gate. godo therefore returns standard_price to
	// every role, and advertisement aside it does not return activity_ids to any
	// role, so the base.group_user gate is an exposure only if godo later gains
	// a portal/public user. That is stated rather than implied.
	probeProductName := securityACLPrefix + " Product " + suffix
	gProduct := createAs(godoAdminCall, "product.product", map[string]interface{}{
		"name": probeProductName, "standard_price": 7.25,
	})
	oProduct := createAs(odooAdminCall, "product.product", map[string]interface{}{
		"name": probeProductName, "standard_price": 7.25,
	})
	leadOf := func(call accessCall, uid int64) int64 {
		t.Helper()
		return createAs(call, "crm.lead", map[string]interface{}{
			"name": securityACLPrefix + " Lead " + suffix, "user_id": uid,
		})
	}
	roleLeads := map[string][2]int64{}
	for _, role := range roles {
		roleLeads[role.key] = [2]int64{
			leadOf(godoAdminCall, sessions[role.key].godoUID),
			leadOf(odooAdminCall, sessions[role.key].odooUID),
		}
	}

	// reaches pins, per exposed field and per role, whether the field comes
	// back. The only godo-vs-reference divergence that hands data to a less
	// privileged role is res.partner.opportunity_count for the base.group_user-
	// only user: godo returns it, the reference refuses with AccessError.
	// product.product.standard_price comes back on both sides to every internal
	// role (the base.group_user gate is not exercised). crm.lead is refused to
	// the "user" role at the MODEL level by ACL on both sides; for the roles
	// that can read a lead godo returns the row with activity_ids DROPPED while
	// the reference returns it, so godo is stricter there: it advertises
	// activity_ids in fields_get but never serves the value. The least
	// privileged role that actually reads the value on the reference is
	// "salesman".
	type gateReach struct {
		model, field, refGate string
		leastRole             string
		ref, godo             map[string]bool
	}
	reaches := []gateReach{
		{
			model: "res.partner", field: "opportunity_count", refGate: "sales_team.group_sale_salesman", leastRole: "user",
			ref:  map[string]bool{"user": false, "salesman": true, "manager": true},
			godo: map[string]bool{"user": true, "salesman": true, "manager": true},
		},
		{
			model: "product.product", field: "standard_price", refGate: "base.group_user", leastRole: "user",
			ref:  map[string]bool{"user": true, "salesman": true, "manager": true},
			godo: map[string]bool{"user": true, "salesman": true, "manager": true},
		},
		{
			// godo declares activity_ids without a groups key (the metadata
			// half pins that) but drops it from every readable row, so no role
			// receives the value from godo.
			model: "crm.lead", field: "activity_ids", refGate: "base.group_user", leastRole: "salesman",
			ref:  map[string]bool{"user": false, "salesman": true, "manager": true},
			godo: map[string]bool{"user": false, "salesman": false, "manager": false},
		},
	}
	recordFor := func(model, role string, gProduct, oProduct int64) (int64, int64) {
		switch model {
		case "res.partner":
			return sessions[role].godoPartner, sessions[role].odooPartner
		case "product.product":
			return gProduct, oProduct
		case "crm.lead":
			return roleLeads[role][0], roleLeads[role][1]
		}
		t.Fatalf("SEC-003b has no probe record for model %q", model)
		return 0, 0
	}
	// readState separates "the row was refused" (rows == 0) from "the row came
	// back but the field was dropped" (rows > 0, has == false), so a godo role
	// that cannot reach a field is described accurately: a model-level ACL
	// refusal is not the same as godo advertising a field it never returns.
	readState := func(result interface{}, class *rpcErrorClass, field string) (rows int, has bool) {
		if class != nil {
			return 0, false
		}
		list := asMapList(result)
		if len(list) == 0 {
			return 0, false
		}
		_, has = list[0][field]
		return len(list), has
	}
	for _, probe := range reaches {
		for _, role := range []string{"user", "salesman", "manager"} {
			session := sessions[role]
			if session == nil {
				t.Fatalf("role %q was not resolved by resolveACLRoles", role)
			}
			wantGodo, ok := probe.godo[role]
			if !ok {
				t.Fatalf("SEC-003b has no recorded godo expectation for %s.%s / %s", probe.model, probe.field, role)
			}
			wantRef, ok := probe.ref[role]
			if !ok {
				t.Fatalf("SEC-003b has no recorded reference expectation for %s.%s / %s", probe.model, probe.field, role)
			}
			gID, oID := recordFor(probe.model, role, gProduct, oProduct)
			gRes, gClass := session.godo(t, probe.model, "read",
				[]interface{}{int64IDs([]int64{gID}), []interface{}{probe.field}}, nil)
			oRes, oClass := session.odoo(t, probe.model, "read",
				[]interface{}{int64IDs([]int64{oID}), []interface{}{probe.field}}, nil)
			gRows, gHas := readState(gRes, gClass, probe.field)
			oRows, oHas := readState(oRes, oClass, probe.field)
			gReturns := gRows > 0 && gHas
			oReturns := oRows > 0 && oHas

			if gReturns != wantGodo {
				t.Errorf("SEC-003b drift: godo %s.%s returned to the %s role = %t, want recorded %t (class=%s)",
					probe.model, probe.field, role, gReturns, wantGodo, accessClassString(gClass))
			}
			if oReturns != wantRef {
				t.Errorf("SEC-003b drift: reference %s.%s returned to the %s role = %t, want recorded %t (class=%s)",
					probe.model, probe.field, role, oReturns, wantRef, accessClassString(oClass))
			}
			if role == probe.leastRole {
				if !gReturns && gClass != nil && gClass.Name != accessErrorClass {
					t.Errorf("SEC-003b godo %s.%s refusal for the least privileged role %s is %q, want %s",
						probe.model, probe.field, role, gClass.Name, accessErrorClass)
				}
				switch {
				case gReturns && !oReturns:
					t.Logf("SECURITY-RELEVANT DIVERGENCE (SEC-003b): godo returns %s.%s to the least privileged role %s (reference gate %s) while the reference WITHHOLDS it (godo class=%s, reference class=%s)",
						probe.model, probe.field, role, probe.refGate, accessClassString(gClass), accessClassString(oClass))
				case gReturns == oReturns:
					t.Logf("SEC-003b equivalent (least privileged role %s): %s.%s returned=%t on both sides; reference gate %s is not exercised by this internal role",
						role, probe.model, probe.field, gReturns, probe.refGate)
				default:
					t.Logf("SEC-003b godo stricter (not security-relevant): godo withholds %s.%s from the least privileged role %s (godo class=%s) while the reference returns it",
						probe.model, probe.field, role, accessClassString(gClass))
				}
			}
			t.Logf("SEC-003b reach: %s.%s (reference gate %s) role %s -> godo rows=%d hasField=%t (returned=%t, class=%s); reference rows=%d hasField=%t (returned=%t, class=%s)",
				probe.model, probe.field, probe.refGate, role, gRows, gHas, gReturns, accessClassString(gClass), oRows, oHas, oReturns, accessClassString(oClass))
		}
	}
	t.Logf("SEC-003b note: every fixture role carries base.group_user and godo has no portal/public/share group, so no godo role exercises the base.group_user gate on product.product.standard_price or crm.lead.activity_ids. godo returns standard_price to all three roles, so that exposure is real only for a portal/public user godo cannot currently represent; godo drops activity_ids from every readable crm.lead row (godo stricter than the reference), so its ungated fields_get advertisement is a fields_get/read inconsistency rather than a data exposure. res.partner.opportunity_count is the one field godo actually returns over the reference's AccessError refusal")
}

// REF-001i: resolve ir.module.module's godo-only `version` column and pin the
// reference's crossed version naming so a later cleanup does not "correct"
// godo's latest_version into the wrong field.
//
// Live measurement on godo_oh (2026-09-20) found `version` inert: it held the
// manifest version captured at first registration and was never advanced
// (base 1.0 while latest_version was 1.0.13), and every reader -- the
// installer's upgrade path, ListModulesNeedingUpgrade, StateManager.SetState
// and internal/api/rest/menus.go -- uses installed_version or latest_version.
// The pinned Odoo 18 reference declares no `version` field at all, so the
// column was dropped (base manifest 1.0.13 -> 1.0.14, migration 000015).
//
// The reference's two version fields are crossed: latest_version is the
// STORED field labelled "Installed Version" and installed_version is the
// NON-STORED field labelled "Latest Version". godo keeps the two names with
// the intuitive labels, and its installed_version is stored -- the reference's
// non-stored installed_version is recorded as still-absent coverage, not built
// by this cleanup. This test pins those facts: godo must not declare `version`,
// the reference's crossed labels must still be crossed, and the two shared
// names must still carry the recorded label/store divergences. If someone
// renames godo's latest_version to hold the installed version, or swaps the
// labels, the recorded divergence no longer matches and the test fails.
func TestDifferentialIrModuleModuleVersionNaming(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping ir.module.module version-naming differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	attributes := []interface{}{"store", "string", "type"}
	ref, err := referenceFieldAttrs(ctx, h.odoo, "ir.module.module", attributes)
	if err != nil {
		t.Fatalf("reference fields_get(ir.module.module) failed: %v", err)
	}
	godo, err := godoFieldAttrs(ctx, h, t, "ir.module.module", attributes)
	if err != nil {
		t.Fatalf("godo fields_get(ir.module.module) failed: %v", err)
	}

	// The godo-only `version` column is gone from both the registry and the
	// reference. A `version` reappearing on either side invalidates REF-001i.
	if _, ok := ref["version"]; ok {
		t.Errorf("reference ir.module.module now declares a `version` field; REF-001i assumed it has none -- re-measure before changing this test")
	}
	if _, ok := godo["version"]; ok {
		t.Errorf("godo still declares ir.module.module.version; REF-001i dropped it and base migration 000015 removes the column")
	}

	// The reference's crossed naming, pinned literally.
	assertCrossedVersionField(t, ref, "latest_version", true, "Installed Version")
	assertCrossedVersionField(t, ref, "installed_version", false, "Latest Version")

	// godo's latest_version must stay the latest available version (stored,
	// uncrossed label). It is the field a future cleanup might wrongly rename
	// to the installed version because the reference stores its installed
	// version under that name.
	if got := godo["latest_version"]; got == nil {
		t.Errorf("godo no longer declares ir.module.module.latest_version; on the reference that name holds the installed version and on godo it is the latest available version -- do not rename it away")
	} else {
		if store, _ := got["store"].(bool); !store {
			t.Errorf("godo ir.module.module.latest_version store=%v, want true", got["store"])
		}
		if label := stringAttr(got["string"]); label != "Latest Version" {
			t.Errorf("godo ir.module.module.latest_version label=%q, want the uncrossed %q; re-read REF-001i's crossing note before \"fixing\" it", label, "Latest Version")
		}
	}

	// godo stores installed_version where the reference computes it unstored;
	// that divergence is recorded, not accidental.
	if got := godo["installed_version"]; got == nil {
		t.Errorf("godo no longer declares ir.module.module.installed_version")
	} else {
		if store, _ := got["store"].(bool); !store {
			t.Errorf("godo ir.module.module.installed_version store=%v, want true (recorded divergence from the reference's non-stored field)", got["store"])
		}
		if label := stringAttr(got["string"]); label != "Installed Version" {
			t.Errorf("godo ir.module.module.installed_version label=%q, want %q", label, "Installed Version")
		}
	}

	t.Logf("equivalent: godo declares no ir.module.module.version; reference latest_version is stored and labelled %q while installed_version is non-stored and labelled %q (crossed); godo keeps latest_version/installed_version with intuitive labels and stores installed_version (recorded divergence)",
		"Installed Version", "Latest Version")
}

// assertCrossedVersionField pins the reference's crossed version naming: field
// `name` must exist with the given store flag and label.
func assertCrossedVersionField(t *testing.T, fields map[string]map[string]interface{}, name string, wantStore bool, wantLabel string) {
	t.Helper()
	meta := fields[name]
	if meta == nil {
		t.Errorf("reference ir.module.module.%s is absent; REF-001i pins its crossed naming", name)
		return
	}
	if store, _ := meta["store"].(bool); store != wantStore {
		t.Errorf("reference ir.module.module.%s store=%v, want %t", name, meta["store"], wantStore)
	}
	if label := stringAttr(meta["string"]); label != wantLabel {
		t.Errorf("reference ir.module.module.%s label=%q, want the crossed %q", name, label, wantLabel)
	}
}

// divergence is one field where godo and the reference legitimately disagree on
// store, with the reason recorded in the ledger.
type divergence struct {
	godo   bool
	ref    bool
	reason string
}

// TestFieldsGetStoredFieldsHaveColumns is the godo-only invariant the ledger
// says could not be written while `store` was wrong: every field that reports
// store=True on the models this slice covers must back a real column in the dev
// schema. It reads fields_get over the live JSON-RPC surface and
// information_schema.columns from the dev database (not the reference), so it
// catches a store flag that promises storage godo does not have.
func TestFieldsGetStoredFieldsHaveColumns(t *testing.T) {
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	dbName := envOr("DB_NAME", "godo_oh")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		envOr("DB_USER", "godo"), envOr("DB_PASSWORD", "godo"),
		envOr("DB_HOST", "localhost"), envOr("DB_PORT", "5434"), dbName)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("dev database %q is not reachable (%v); this test inspects its schema", dbName, err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("dev database %q is not reachable (%v); this test inspects its schema", dbName, err)
	}

	models := []struct{ name, table string }{
		{"res.partner", "res_partner"},
		{"product.product", "product_product"},
		{"crm.tag", "crm_tag"},
		{"ir.rule", "ir_rule"},
		{"crm.lead", "crm_lead"},
		{"crm.activity", "crm_activity"},
		{"crm.activity.type", "crm_activity_type"},
		{"crm.stage", "crm_stage"},
		{"crm.team", "crm_team"},
		{"crm.lost.reason", "crm_lost_reason"},
		{"product.category", "product_category"},
		{"product.uom", "product_uom"},
		{"product.uom.categ", "product_uom_categ"},
		{"utm.campaign", "utm_campaign"},
		{"utm.medium", "utm_medium"},
		{"utm.source", "utm_source"},
		{"res.company", "res_company"},
		{"res.country", "res_country"},
		{"res.country.state", "res_country_state"},
		{"res.currency", "res_currency"},
		{"res.lang", "res_lang"},
		{"res.users", "res_users"},
		{"ir.actions.act_window", "ir_actions_act_window"},
		{"ir.actions.report", "ir_actions_report"},
		{"ir.actions.server", "ir_actions_server"},
		{"ir.actions.url", "ir_actions_url"},
		{"ir.attachment", "ir_attachment"},
		{"ir.config_parameter", "ir_config_parameter"},
		{"ir.cron", "ir_cron"},
		{"ir.ui.menu", "ir_ui_menu"},
		{"ir.sequence", "ir_sequence"},
		{"ir.sequence.date_range", "ir_sequence_date_range"},
		{"ir.model", "ir_model"},
		{"ir.model.fields", "ir_model_fields"},
		{"ir.model.access", "ir_model_access"},
		{"ir.model.fields.access", "ir_model_fields_access"},
		{"res.groups", "res_groups"},
		{"ir.model.data", "ir_model_data"},
		{"ir.module.module", "ir_module_module"},
		{"ir.module.dependency", "ir_module_dependency"},
		{"ir.workflow", "ir_workflow"},
		{"ir.workflow.state", "ir_workflow_state"},
		{"ir.workflow.transition", "ir_workflow_transition"},
	}
	for _, model := range models {
		store, err := godoFieldStore(ctx, h, t, model.name)
		if err != nil {
			t.Fatalf("godo fields_get(%s, store): %v", model.name, err)
		}
		columns, err := tableColumns(ctx, pool, model.table)
		if err != nil {
			t.Fatalf("read information_schema.columns for %s: %v", model.table, err)
		}
		if len(columns) == 0 {
			t.Skipf("table %s is absent from %s; install the modules that declare %s", model.table, dbName, model.name)
		}

		var stored []string
		for field, isStored := range store {
			if !isStored {
				continue
			}
			stored = append(stored, field)
			if !columns[field] {
				t.Errorf("%s.%s reports store=True but %s has no column %q (columns: %v)",
					model.name, field, model.table, field, columnNameList(columns))
			}
		}
		sort.Strings(stored)
		t.Logf("equivalent: %s reports %d stored fields and each has a column in %s: %v",
			model.name, len(stored), model.table, stored)
	}
}

func tableColumns(ctx context.Context, pool *pgxpool.Pool, table string) (map[string]bool, error) {
	rows, err := pool.Query(ctx,
		`SELECT column_name FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1`,
		table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func columnNameList(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func joinLines(lines []string) string {
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n  "
		}
		out += line
	}
	return out
}

// referenceFieldStore reads fields_get(attributes=["store"]) from the reference
// and returns the store flag for every field it reports.
func referenceFieldStore(ctx context.Context, h *diffHarness, model string) (map[string]bool, error) {
	var fields map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, model, "fields_get",
		[]interface{}{[]interface{}{}}, map[string]interface{}{"attributes": []interface{}{"store"}}, &fields); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(fields))
	for name, raw := range fields {
		meta, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if store, ok := meta["store"].(bool); ok {
			out[name] = store
		}
	}
	return out, nil
}

// godoFieldStore reads the same attributes over godo's JSON-RPC surface.
func godoFieldStore(ctx context.Context, h *diffHarness, t *testing.T, model string) (map[string]bool, error) {
	t.Helper()
	result, class, err := h.godoExecuteKW(t, model, "fields_get",
		[]interface{}{[]interface{}{}}, map[string]interface{}{"attributes": []interface{}{"store"}})
	if err != nil {
		return nil, fmt.Errorf("class=%v err=%w", class, err)
	}
	fields, ok := result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected fields_get result type %T", result)
	}
	out := make(map[string]bool, len(fields))
	for name, raw := range fields {
		meta, ok := raw.(map[string]interface{})
		if !ok {
			t.Errorf("fields_get(%s).%s is %T, want an object", model, name, raw)
			continue
		}
		store, ok := meta["store"].(bool)
		if !ok {
			t.Errorf("fields_get(%s).%s.store is %v (%T), want bool", model, name, meta["store"], meta["store"])
			continue
		}
		out[name] = store
	}
	return out, nil
}

// Differential coverage for ORM-006's related/inverse metadata gap: the
// reference's fields_get reports `related` for a delegated or related field
// (product.product.name reads through product_tmpl_id, res.users.name through
// partner_id because res.users _inherits res.partner) and `relation_field` for
// a one2many's inverse (sale.order.order_line -> order_id), where godo exposed
// neither key. godo now derives `related` from the registry's delegation map
// and `relation_field` from a one2many's declared relation field (mirrored as
// `inverse`). This compares those keys on the models both systems share: a
// reference-only key is a recorded gap because godo stores the field itself
// and must not fake a related path, while a godo value the reference does not
// declare, or contradicts, fails. ORM-001b pins the reference-only `depends`
// and `readonly` mismatch counts -- and the per-model related/relation_field gap
// totals -- as recorded baselines that fail when they move. The values were
// re-measured on 2026-09-20; before that they were only counted and logged, so
// those legs could not fail however far the two sides diverged.
//
// Read-only on both systems: it creates no records, so there is no ZQ7 cleanup.
func TestDifferentialFieldsGetRelatedInverse(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping fields_get related/inverse differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	models := []string{
		"res.partner", "product.product", "account.move.line", // the three named for this slice
		"res.users", "res.company", // reference delegated fields (res.users _inherits res.partner)
		"sale.order", "account.move", "product.category", // one2many inverse fields godo declares
	}
	attributes := []interface{}{"related", "inverse", "relation_field", "depends", "readonly"}

	// ORM-001b recorded baselines. Until this change the quantities below were
	// counted and logged but never asserted, so the legs could not fail however
	// far the two sides diverged. They are pinned as EXACT values, not as
	// not-worse-than inequalities: an inequality would let a silent improvement
	// (godo closing a gap) pass unnoticed, which is exactly how these legs
	// became inert, while an exact pin forces every movement -- improvement or
	// regression -- to be looked at. related/relation_field gaps are pinned per
	// model as well as in total because the measured drift is model-local
	// (product.product alone holds 10 of the 22 related gaps), so a model-level
	// map localises a failure to the model that moved instead of showing only a
	// shifted total. A failure means: re-measure against the pinned reference
	// and the isolated server, confirm the change is intended, and update the
	// baseline in the same commit.
	type metadataGapBaseline struct {
		relatedGaps  int
		relationGaps int
	}
	recordedGaps := map[string]metadataGapBaseline{
		"res.partner":       {relatedGaps: 0, relationGaps: 0},
		"product.product":   {relatedGaps: 10, relationGaps: 0},
		"account.move.line": {relatedGaps: 2, relationGaps: 0},
		"res.users":         {relatedGaps: 3, relationGaps: 0},
		"res.company":       {relatedGaps: 7, relationGaps: 0},
		"sale.order":        {relatedGaps: 0, relationGaps: 0},
		"account.move":      {relatedGaps: 0, relationGaps: 0},
		"product.category":  {relatedGaps: 0, relationGaps: 0},
	}
	const (
		recordedRelatedGapsTotal  = 22
		recordedRelationGapsTotal = 0
		// Was 58 until 2026-10-15, when fields_get began emitting `depends`
		// (commit 3022901, softhouse run 2026-10-11-core-mechanical T4). This
		// counts fields where the REFERENCE declares a non-empty depends and
		// godo declares none, so it fell by 9: nine shared fields now carry
		// matching dependency metadata that previously carried none. The
		// remaining 49 are fields whose godo compute graph genuinely declares
		// no dependency where Odoo's does -- a real gap, not a reporting one.
		// Re-measured twice against the pinned reference and a reviewer
		// rebuilt from the tree; related, relation_field and readonly were
		// unchanged at 22/0/9, so the change touched only `depends`.
		recordedDependsGapsTotal   = 49
		recordedReadonlyMismatches = 9
	)

	var relatedGaps, relationGaps, dependsGaps, readonlyMismatches, inverseEmitted int
	observedGaps := map[string]metadataGapBaseline{}
	for _, model := range models {
		ref, err := referenceFieldAttrs(ctx, h.odoo, model, attributes)
		if err != nil {
			t.Fatalf("reference fields_get(%s) failed: %v", model, err)
		}
		godo, err := godoFieldAttrs(ctx, h, t, model, attributes)
		if err != nil {
			t.Fatalf("godo fields_get(%s) failed: %v", model, err)
		}

		var modelRelated, modelRelation int
		for name, gAttrs := range godo {
			rAttrs, shared := ref[name]
			if !shared {
				continue // godo-only field; the field-set/store differential covers that
			}

			rRelated, gRelated := stringAttr(rAttrs["related"]), stringAttr(gAttrs["related"])
			switch {
			case gRelated != "" && rRelated == "":
				t.Errorf("fields_get(%s).%s.related = %q, but the reference declares no related path for a shared field", model, name, gRelated)
			case gRelated != "" && gRelated != rRelated:
				t.Errorf("fields_get(%s).%s.related = %q, reference reports %q", model, name, gRelated, rRelated)
			case gRelated == "" && rRelated != "":
				relatedGaps++
				modelRelated++
				if modelRelated <= 3 {
					t.Logf("recorded gap: reference reports fields_get(%s).%s.related = %q, godo stores the field locally", model, name, rRelated)
				}
			}

			// The reference names a one2many's inverse `relation_field`; godo
			// emits that key for parity and mirrors the same value as `inverse`.
			rInverse, gInverse := stringAttr(rAttrs["relation_field"]), stringAttr(gAttrs["relation_field"])
			if alias := stringAttr(gAttrs["inverse"]); alias != gInverse {
				t.Errorf("fields_get(%s).%s.inverse = %q but relation_field = %q; the inverse alias must mirror the reference key", model, name, alias, gInverse)
			}
			switch {
			case gInverse != "" && rInverse == "":
				t.Errorf("fields_get(%s).%s.relation_field = %q, but the reference declares no such inverse", model, name, gInverse)
			case gInverse != "" && gInverse != rInverse:
				t.Errorf("fields_get(%s).%s.relation_field = %q, reference reports %q", model, name, gInverse, rInverse)
			case gInverse != "":
				inverseEmitted++
			case rInverse != "":
				relationGaps++
				modelRelation++
				if modelRelation <= 3 {
					t.Logf("recorded gap: reference reports fields_get(%s).%s.relation_field = %q, godo declares no inverse for that one2many", model, name, rInverse)
				}
			}

			if len(stringSliceAttr(rAttrs["depends"])) > 0 && len(stringSliceAttr(gAttrs["depends"])) == 0 {
				dependsGaps++
			}
			if rReadonly, ok := rAttrs["readonly"].(bool); ok {
				if gReadonly, ok := gAttrs["readonly"].(bool); ok && gReadonly != rReadonly {
					readonlyMismatches++
				}
			}
		}
		observedGaps[model] = metadataGapBaseline{relatedGaps: modelRelated, relationGaps: modelRelation}
		t.Logf("fields_get(%s): related gaps %d, relation_field gaps %d", model, modelRelated, modelRelation)
	}
	t.Logf("reference-only metadata gaps recorded: related=%d relation_field=%d depends=%d; readonly mismatches=%d (recorded baseline, asserted below)",
		relatedGaps, relationGaps, dependsGaps, readonlyMismatches)

	// ORM-001b: these assertions are the whole point of this change -- the
	// quantities used to be logged and never asserted, so they could not fail.
	// Pin them exactly.
	for _, model := range models {
		want := recordedGaps[model]
		got := observedGaps[model]
		if got.relatedGaps != want.relatedGaps {
			t.Errorf("fields_get(%s) reference-only `related` gaps = %d, want recorded baseline %d; the related metadata moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedGaps in the same commit", model, got.relatedGaps, want.relatedGaps)
		}
		if got.relationGaps != want.relationGaps {
			t.Errorf("fields_get(%s) reference-only `relation_field` gaps = %d, want recorded baseline %d; the inverse metadata moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedGaps in the same commit", model, got.relationGaps, want.relationGaps)
		}
	}
	if relatedGaps != recordedRelatedGapsTotal {
		t.Errorf("reference-only `related` gaps total = %d, want recorded baseline %d; re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedRelatedGapsTotal in the same commit", relatedGaps, recordedRelatedGapsTotal)
	}
	if relationGaps != recordedRelationGapsTotal {
		t.Errorf("reference-only `relation_field` gaps total = %d, want recorded baseline %d; re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedRelationGapsTotal in the same commit", relationGaps, recordedRelationGapsTotal)
	}
	if dependsGaps != recordedDependsGapsTotal {
		t.Errorf("reference-only `depends` gaps = %d, want recorded baseline %d; the dependency metadata moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedDependsGapsTotal in the same commit", dependsGaps, recordedDependsGapsTotal)
	}
	if readonlyMismatches != recordedReadonlyMismatches {
		t.Errorf("`readonly` mismatches = %d, want recorded baseline %d; the readonly metadata moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedReadonlyMismatches in the same commit", readonlyMismatches, recordedReadonlyMismatches)
	}
	if inverseEmitted == 0 {
		t.Errorf("godo emitted no relation_field for any shared one2many field; the reference declares inverses for these models, so the registry's declared relation field is not reaching fields_get")
	} else {
		t.Logf("godo emitted a matching relation_field for %d shared one2many fields", inverseEmitted)
	}

	// ORM-001c: the field-level `domain` leg. The reference advertises a
	// `domain` attribute on fields_get naming the record filter a relational
	// field applies; godo's fields_get case emits no `domain` key at all, so a
	// client that never receives the restriction cannot enforce it -- this is
	// user-visible behaviour, not metadata bookkeeping. of ORM-001a's seven
	// unemitted attributes (compute, depends, digits, domain, context, default
	// and the reference's inverse method) only `depends` (pinned by ORM-001b
	// above, not duplicated here) and `domain` are declared on shared fields at
	// all; compute, digits, context and default are declared on NO shared field
	// of these five models, so godo's silence there hides nothing and they are
	// deliberately NOT pinned. This leg records the exact per-model set of
	// shared fields the reference restricts and asserts godo conveys none. The
	// pins are exact sets, not counts, so a newly restricted field on either
	// side is named when it appears.
	domainModels := []string{"res.partner", "sale.order", "crm.lead", "product.product", "account.move"}
	recordedDomainFields := map[string][]string{
		"res.partner":     {"state_id"},
		"sale.order":      {"opportunity_id", "partner_id", "user_id"},
		"crm.lead":        {"partner_id", "stage_id", "state_id", "team_id", "user_id"},
		"product.product": {},
		"account.move":    {"journal_id", "partner_id"},
	}
	godoDomainEmitted := 0
	for _, model := range domainModels {
		ref, err := referenceFieldAttrs(ctx, h.odoo, model, []interface{}{"domain"})
		if err != nil {
			t.Fatalf("reference fields_get(%s, domain) failed: %v", model, err)
		}
		godo, err := godoFieldAttrs(ctx, h, t, model, []interface{}{"domain"})
		if err != nil {
			t.Fatalf("godo fields_get(%s, domain) failed: %v", model, err)
		}
		var observed []string
		for name, gAttrs := range godo {
			if domain := stringAttr(gAttrs["domain"]); domain != "" {
				godoDomainEmitted++
				t.Errorf("fields_get(%s).%s.domain = %q, but godo is not expected to convey field-level domains at all", model, name, domain)
			}
			rAttrs, shared := ref[name]
			if !shared {
				continue
			}
			if refDomain := stringAttr(rAttrs["domain"]); refDomain != "" {
				observed = append(observed, name)
			}
		}
		sort.Strings(observed)
		want := append([]string(nil), recordedDomainFields[model]...)
		sort.Strings(want)
		if !equalStrings(observed, want) {
			t.Errorf("fields_get(%s) reference-domain shared fields = %v, want recorded baseline %v; the field-level domain metadata moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedDomainFields in the same commit", model, observed, want)
		} else {
			t.Logf("recorded baseline: reference declares a domain on %d shared %s fields: %v", len(observed), model, observed)
		}
	}
	if godoDomainEmitted == 0 {
		t.Logf("godo conveys no field-level `domain` on any field of %v, matching the recorded gap", domainModels)
	}
}

// referenceFieldAttrs reads fields_get(attributes=...) from the reference and
// returns each field's attribute map.
func referenceFieldAttrs(ctx context.Context, odoo *OdooAdapter, model string, attributes []interface{}) (map[string]map[string]interface{}, error) {
	var fields map[string]interface{}
	if err := odoo.ExecuteKW(ctx, model, "fields_get",
		[]interface{}{[]interface{}{}}, map[string]interface{}{"attributes": attributes}, &fields); err != nil {
		return nil, err
	}
	return normalizeFieldAttrs(fields), nil
}

// godoFieldAttrs reads the same attributes over godo's JSON-RPC surface.
func godoFieldAttrs(ctx context.Context, h *diffHarness, t *testing.T, model string, attributes []interface{}) (map[string]map[string]interface{}, error) {
	t.Helper()
	result, class, err := h.godoExecuteKW(t, model, "fields_get",
		[]interface{}{[]interface{}{}}, map[string]interface{}{"attributes": attributes})
	if err != nil {
		return nil, fmt.Errorf("class=%v err=%w", class, err)
	}
	fields, ok := result.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected fields_get result type %T", result)
	}
	return normalizeFieldAttrs(fields), nil
}

func normalizeFieldAttrs(fields map[string]interface{}) map[string]map[string]interface{} {
	out := make(map[string]map[string]interface{}, len(fields))
	for name, raw := range fields {
		if meta, ok := raw.(map[string]interface{}); ok {
			out[name] = meta
		}
	}
	return out
}

func stringAttr(value interface{}) string {
	text, _ := value.(string)
	return text
}

func stringSliceAttr(value interface{}) []string {
	items, _ := value.([]interface{})
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}
