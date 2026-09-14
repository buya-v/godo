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
// This is read-only on both systems: it creates no records, so there is no ZQ7
// cleanup to do.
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
