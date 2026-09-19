package compatdiff

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

const windowActionModel = "ir.actions.act_window"

// TestDifferentialWindowActionRead pins ACT-002/RPC-001: a window action created
// without domain or context must read back the reference's defaults over
// JSON-RPC, domain False and context "{}". godo's columns are nullable and scan
// NULL, so the JSON-RPC layer synthesises those forms (empty context -> "{}")
// while REST and the React action loader keep the Go-native null.
//
// The reference's own search_read shape passes the field list as the second
// positional argument; that shape used to return every column instead of the
// requested ones, so the second subtest locks the projection down too. Ids
// differ between the two databases, so each call filters on its own id and the
// scalar fields must then agree exactly.
func TestDifferentialWindowActionRead(t *testing.T) {
	h := setupRecordAPIHarness(t)

	if !h.referenceHasModel(t, windowActionModel) {
		t.Skipf("reference database has no %s model", windowActionModel)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := "ZQ7ACT002-" + suffix
	createValues := map[string]interface{}{
		"name":      name,
		"res_model": "res.partner",
		"view_mode": "list,form",
		"target":    "current",
	}

	var godoAction, odooAction int64
	t.Cleanup(func() {
		// The test context is cancelled by the time cleanups run, so use a fresh
		// one to actually remove the probe actions.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if godoAction != 0 {
			h.godoDeleteModel(t, windowActionModel, godoAction)
		}
		if odooAction != 0 {
			h.odooUnlinkModel(t, windowActionModel, odooAction)
		}
	})

	godoAction = h.godoCreateModel(t, windowActionModel, createValues)
	odooAction = h.odooCreateModel(t, windowActionModel, createValues)

	fields := []interface{}{"domain", "context", "res_model", "view_mode", "target"}

	t.Run("read", func(t *testing.T) {
		godoRecord := h.windowActionRecord(t, "godo", godoAction, fields)
		odooRecord := h.windowActionRecord(t, "reference", odooAction, fields)

		assertWireFalse(t, "godo window action domain", godoRecord["domain"])
		assertWireFalse(t, "reference window action domain", odooRecord["domain"])

		if godoRecord["context"] != "{}" {
			t.Errorf("godo window action context = %#v, want \"{}\" like the reference", godoRecord["context"])
		}
		if odooRecord["context"] != "{}" {
			t.Errorf("reference window action context = %#v, want \"{}\"", odooRecord["context"])
		}

		for _, field := range []string{"res_model", "view_mode", "target"} {
			if got, want := fmt.Sprint(godoRecord[field]), fmt.Sprint(odooRecord[field]); got != want {
				t.Errorf("window action %s diverges: godo %#v != reference %#v", field, godoRecord[field], odooRecord[field])
			}
		}
	})

	t.Run("search_read positional fields", func(t *testing.T) {
		// Only the requested fields may come back; the reference errors on an
		// unknown field and godo used to over-fetch every column here.
		godoFound := asRecordList(t, "godo window action search_read",
			h.callModelRPC(t, "godo", windowActionModel, "search_read",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", godoAction}}, fields}))
		odooFound := asRecordList(t, "reference window action search_read",
			h.callModelRPC(t, "reference", windowActionModel, "search_read",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", odooAction}}, fields}))
		if len(godoFound) != 1 || len(odooFound) != 1 {
			t.Fatalf("window action search_read returned godo=%d reference=%d rows, want 1 each", len(godoFound), len(odooFound))
		}
		if _, overFetched := godoFound[0]["name"]; overFetched {
			t.Errorf("godo search_read returned name although only %v were requested: %v", fields, godoFound[0])
		}
		assertWireFalse(t, "godo search_read domain", godoFound[0]["domain"])
		assertWireFalse(t, "reference search_read domain", odooFound[0]["domain"])
		if godoFound[0]["context"] != "{}" {
			t.Errorf("godo search_read context = %#v, want \"{}\" like the reference", godoFound[0]["context"])
		}
		if odooFound[0]["context"] != "{}" {
			t.Errorf("reference search_read context = %#v, want \"{}\"", odooFound[0]["context"])
		}
	})
}

// windowActionRecord reads one window action over JSON-RPC on the chosen side.
func (h *diffHarness) windowActionRecord(t *testing.T, side string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	records := asRecordList(t, side+" window action read",
		h.callModelRPC(t, side, windowActionModel, "read", []interface{}{[]interface{}{id}, fields}))
	if len(records) != 1 {
		t.Fatalf("%s window action read of id %d returned %d records, want 1", side, id, len(records))
	}
	return records[0]
}

// ---------------------------------------------------------------------------
// ACT-001: window-action differential over the real main-menu actions.
//
// The read-back test above pins a throwaway action's defaults. ACT-001 is
// broader: the module-defined window actions that drive the main menus must
// match the pinned Odoo 18 reference on the fields a client consumes -
// res_model, view_mode, domain, context, target, limit and the views list - for
// the same semantic action. Physical action ids differ between the databases
// and must never be compared; Odoo's module xmlids are resolved through
// ir.model.data on both systems instead. godo's own module XML uses different
// ids for some of these actions (contacts.action_contacts is
// base.action_partners, sale.action_orders is sales.action_sale_orders, ...),
// so every pair names both xmlids explicitly.
//
// For each pair the suite computes which of the seven fields are equivalent
// and pins that parity below: equivalent lists the fields that must match, and
// divergenceNotes carries a reason for every field that is expected to differ.
// The two sets must classify all seven fields. If godo's surface changes - an
// equivalent field regresses, a divergent field starts matching, or a
// divergence is left unexplained - the pinned classification no longer holds
// and the test fails, so the ledger cannot silently drift.
//
// The suite is read-only: it resolves and reads existing module data on both
// systems and creates no records, so nothing needs cleanup.
// ---------------------------------------------------------------------------

// actWindowComparedFields is the ACT-001 field set, in report order.
var actWindowComparedFields = []string{
	"res_model", "view_mode", "domain", "context", "target", "limit", "views",
}

type actWindowActionPair struct {
	label string

	refModule string
	refName   string

	godoModule string
	godoName   string

	// godoMissing records that godo deliberately carries no equivalent action
	// yet: the pair must resolve on the reference and be absent on godo.
	godoMissing bool
	// missingModel is the res_model checked for absence when godoMissing is set.
	missingModel string

	// equivalent lists the compared fields expected to match after
	// normalization; every other compared field is expected to diverge.
	equivalent []string
	// divergenceNotes explains each field expected to diverge.
	divergenceNotes map[string]string
}

func actWindowActionPairs() []actWindowActionPair {
	return []actWindowActionPair{
		{
			label:     "contacts-partners",
			refModule: "contacts", refName: "action_contacts",
			godoModule: "base", godoName: "action_partners",
			equivalent: []string{"res_model", "domain", "context", "target", "limit"},
			divergenceNotes: map[string]string{
				"view_mode": "the reference exposes kanban,list,form,activity; godo exposes kanban,list,form (activity needs the mail module, see VIEW-003)",
				"views":     "godo computes views from its own kanban,list,form view_mode, so its mode sequence stops there while the reference's follows kanban,list,form,activity",
			},
		},
		{
			label:     "sale-orders",
			refModule: "sale", refName: "action_orders",
			godoModule: "sales", godoName: "action_sale_orders",
			equivalent: []string{"res_model", "context", "target", "limit"},
			divergenceNotes: map[string]string{
				"view_mode": "the reference exposes list,kanban,form,calendar,pivot,graph,activity; godo exposes list,form,kanban,calendar,pivot,graph (activity needs the mail module, see VIEW-003)",
				"domain":    "the reference hides draft/sent/cancelled orders; godo filters on active",
				"views":     "godo computes views from its own list,form,kanban,calendar,pivot,graph view_mode, so its mode sequence stops there while the reference's follows list,kanban,form,calendar,pivot,graph,activity",
			},
		},
		{
			label:     "sale-quotations",
			refModule: "sale", refName: "action_quotations_with_onboarding",
			godoModule: "sales", godoName: "action_quotations",
			equivalent: []string{"res_model", "target", "limit"},
			divergenceNotes: map[string]string{
				"view_mode": "the reference exposes list,kanban,form,calendar,pivot,graph,activity; godo exposes list,form,kanban,calendar,pivot,graph (activity needs the mail module, see VIEW-003)",
				"domain":    "the reference has no domain; godo restricts to draft/sent quotations",
				"context":   "the reference seeds search_default_my_quotation; that names a filter in sale.order's search view, and godo's sale.order search view registers only fields (no filter elements), so the key cannot be honoured",
				"views":     "godo computes views from its own list,form,kanban,calendar,pivot,graph view_mode, so its mode sequence stops there while the reference's follows list,kanban,form,calendar,pivot,graph,activity",
			},
		},
		{
			label:     "crm-pipeline",
			refModule: "crm", refName: "crm_lead_action_pipeline",
			godoModule: "crm", godoName: "crm_lead_action_pipeline",
			equivalent: []string{"res_model", "domain", "target", "limit"},
			divergenceNotes: map[string]string{
				"view_mode": "the reference exposes kanban,list,graph,pivot,form,calendar,activity; godo exposes kanban,list,form,calendar,pivot,graph (activity needs the mail module, see VIEW-003)",
				"context":   "godo now seeds default_type='opportunity' (crm.lead.type is a registered field), but cannot honour search_default_assigned_to_me: that names a filter in crm.lead's search view, which godo registers with fields only, so the full context still differs",
				"views":     "godo computes views from its own kanban,list,form,calendar,pivot,graph view_mode, so its mode sequence stops there while the reference's follows kanban,list,graph,pivot,form,calendar,activity",
			},
		},
		{
			label:     "project-projects",
			refModule: "project", refName: "open_view_project_all",
			godoModule: "project", godoName: "action_projects",
			equivalent: []string{"res_model", "view_mode", "domain", "target", "limit", "views"},
			divergenceNotes: map[string]string{
				"context": "the reference seeds default_allow_billable (a field sale_timesheet provides; godo has no sale_timesheet), plus sale_show_partner_name and display_milestone_deadline (sale/project display controls godo does not model), so godo carries no context",
			},
		},
		{
			label:     "project-all-tasks",
			refModule: "project", refName: "action_view_all_task",
			godoModule: "project", godoName: "action_tasks",
			equivalent: []string{"res_model", "target", "limit"},
			divergenceNotes: map[string]string{
				"view_mode": "the reference exposes list,kanban,form,calendar,pivot,graph,activity; godo exposes kanban,list,form,calendar,gantt",
				"domain":    "the reference filters on display_in_project; godo filters on active",
				"context":   "the reference seeds search_default_open_tasks (a filter godo's project.task search view does not register), default_user_ids [(4, uid)] (godo now has project.task user_ids, but its action_tasks carries no context to seed it) and sale_show_partner_name (a display flag godo does not model), so godo carries no context",
				"views":     "godo computes views from its own kanban,list,form,calendar,gantt view_mode; the reference's mode sequence follows list,kanban,form,calendar,pivot,graph,activity",
			},
		},
		{
			label:     "stock-transfers",
			refModule: "stock", refName: "action_picking_tree_all",
			godoModule: "inventory", godoName: "action_picking_tree_all",
			// godo now defines kanban and calendar stock.picking views, so the
			// action's view_mode and the views it computes match the reference.
			equivalent: []string{"res_model", "view_mode", "domain", "target", "limit", "views"},
			divergenceNotes: map[string]string{
				"context": "the reference seeds contact_display=partner_address and default_company_id=allowed_company_ids[0]; godo's generic Transfers action carries no context",
			},
		},
	}
}

// setupWindowActionXmlidHarness connects both systems against the apps
// reference database. It mirrors the other suites' skip rules and, unlike the
// record-writing harnesses, registers no cleanup because it only reads.
func setupWindowActionXmlidHarness(t *testing.T) *diffHarness {
	t.Helper()
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping window-action differential test. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("failed to authenticate to pinned Odoo reference: %v", err)
	}
	return h
}

// TestDifferentialWindowActionsByXmlid resolves the main-menu window actions
// through ir.model.data on both systems and pins their field-level parity.
func TestDifferentialWindowActionsByXmlid(t *testing.T) {
	h := setupWindowActionXmlidHarness(t)

	fields := make([]interface{}, len(actWindowComparedFields))
	for i, field := range actWindowComparedFields {
		fields[i] = field
	}

	for _, pair := range actWindowActionPairs() {
		pair := pair
		t.Run(pair.label, func(t *testing.T) {
			// The pinned reference must carry the action; a missing xmlid means
			// the reference moved, not that godo diverged.
			if pair.godoMissing {
				h.readActionByXmlid(t, "reference", pair.refModule, pair.refName, fields)
				h.assertGodoActionMissing(t, pair)
				t.Logf("divergent (missing on godo): %s.%s has no godo equivalent for res_model %s",
					pair.refModule, pair.refName, pair.missingModel)
				return
			}

			refRecord := h.readActionByXmlid(t, "reference", pair.refModule, pair.refName, fields)

			expected := map[string]bool{}
			for _, field := range pair.equivalent {
				expected[field] = true
			}
			for _, field := range actWindowComparedFields {
				if _, ok := pair.divergenceNotes[field]; !ok && !expected[field] {
					t.Fatalf("%s: field %q is classified neither equivalent nor divergent", pair.label, field)
				}
			}
			for field := range pair.divergenceNotes {
				if expected[field] {
					t.Fatalf("%s: field %q is listed both equivalent and divergent", pair.label, field)
				}
			}

			godoRecord := h.readActionByXmlid(t, "godo", pair.godoModule, pair.godoName, fields)

			actual := map[string]bool{}
			for _, field := range actWindowComparedFields {
				left := normalizeActWindowField(field, refRecord[field])
				right := normalizeActWindowField(field, godoRecord[field])
				if reflect.DeepEqual(left, right) {
					actual[field] = true
					t.Logf("equivalent %-9s %s", field, compactActWindowValue(left))
					continue
				}
				note, recorded := pair.divergenceNotes[field]
				if !recorded {
					t.Errorf("%s: unrecorded divergence on %q: reference=%s godo=%s",
						pair.label, field, compactActWindowValue(refRecord[field]), compactActWindowValue(godoRecord[field]))
					continue
				}
				t.Logf("divergent  %-9s reference=%s godo=%s (%s)",
					field, compactActWindowValue(refRecord[field]), compactActWindowValue(godoRecord[field]), note)
			}

			for _, field := range actWindowComparedFields {
				if expected[field] == actual[field] {
					continue
				}
				t.Errorf("%s: parity for %q changed: expected equivalent=%v but observed equivalent=%v (reference=%s godo=%s)",
					pair.label, field, expected[field], actual[field],
					compactActWindowValue(refRecord[field]), compactActWindowValue(godoRecord[field]))
			}
		})
	}
}

// readActionByXmlid resolves module.name through ir.model.data on one side and
// reads the named window-action fields. It fails the test rather than guessing
// when the xmlid is absent or ambiguous.
func (h *diffHarness) readActionByXmlid(t *testing.T, side, module, name string, fields []interface{}) map[string]interface{} {
	t.Helper()
	domain := []interface{}{
		[]interface{}{"module", "=", module},
		[]interface{}{"name", "=", name},
		[]interface{}{"model", "=", windowActionModel},
	}
	resolved := asRecordList(t, side+" ir.model.data search_read",
		h.callModelRPC(t, side, "ir.model.data", "search_read",
			[]interface{}{domain, []interface{}{"res_id"}}))
	if len(resolved) != 1 {
		t.Fatalf("%s: xmlid %s.%s resolved to %d ir.model.data rows, want exactly 1", side, module, name, len(resolved))
	}
	id := asInt64(resolved[0]["res_id"])
	if id == 0 {
		t.Fatalf("%s: xmlid %s.%s has res_id 0", side, module, name)
	}
	records := asRecordList(t, side+" window action read",
		h.callModelRPC(t, side, windowActionModel, "read", []interface{}{[]interface{}{id}, fields}))
	if len(records) != 1 {
		t.Fatalf("%s: window action %s.%s (id %d) read returned %d rows, want 1", side, module, name, id, len(records))
	}
	return records[0]
}

// assertGodoActionMissing checks that godo carries neither the equivalent
// action for the model nor any action row for it, so the divergence is the
// documented missing capability rather than a changed xmlid.
func (h *diffHarness) assertGodoActionMissing(t *testing.T, pair actWindowActionPair) {
	t.Helper()
	found := asRecordList(t, "godo action search_read for "+pair.missingModel,
		h.callModelRPC(t, "godo", windowActionModel, "search_read",
			[]interface{}{[]interface{}{[]interface{}{"res_model", "=", pair.missingModel}}, []interface{}{"id", "name"}}))
	if len(found) != 0 {
		t.Errorf("%s: godo now exposes a window action for %s (%v); the missing-capability divergence is stale",
			pair.label, pair.missingModel, found)
	}
	t.Logf("equivalent: godo still has no window action for %s, matching the recorded divergence", pair.missingModel)
}

// normalizeActWindowField canonicalizes the two wire forms of domain and
// context. Odoo returns Python-literal strings (single quotes, True/False,
// tuples) while godo returns JSON text; parsing both into Go values makes the
// comparison about the expression, not its spelling. views is reduced to the
// view-mode sequence it encodes (see normalizeActWindowViews). Other fields
// compare verbatim.
func normalizeActWindowField(field string, value interface{}) interface{} {
	switch field {
	case "domain", "context":
		return normalizeActWindowLiteral(value)
	case "views":
		return normalizeActWindowViews(value)
	default:
		return value
	}
}

// normalizeActWindowViews reduces the reference's and godo's views list to the
// view-mode sequence it encodes. The view ids are database-local, like the
// action ids this suite refuses to compare, and the compared actions store no
// specific view bindings, so the only comparable content is which modes the
// action exposes and in what order. A value that is not a list of
// [view_id, view_mode] pairs is returned unchanged so a non-list mismatch still
// surfaces.
func normalizeActWindowViews(value interface{}) interface{} {
	switch typed := value.(type) {
	case nil:
		return nil
	case bool:
		if !typed {
			return nil
		}
		return typed
	case []interface{}:
		modes := make([]interface{}, 0, len(typed))
		for _, entry := range typed {
			pair, ok := entry.([]interface{})
			if !ok || len(pair) < 2 {
				return value
			}
			modes = append(modes, pair[1])
		}
		return modes
	default:
		return value
	}
}

func normalizeActWindowLiteral(value interface{}) interface{} {
	switch typed := value.(type) {
	case nil:
		return nil
	case bool:
		if !typed {
			return nil
		}
		return typed
	case string:
		trimmed := strings.TrimSpace(typed)
		switch trimmed {
		case "", "False", "false", "None", "null":
			return nil
		}
		converted, err := pythonLiteralToJSON(trimmed)
		if err != nil {
			return trimmed
		}
		var parsed interface{}
		if err := json.Unmarshal([]byte(converted), &parsed); err != nil {
			return trimmed
		}
		return parsed
	default:
		return value
	}
}

// pythonLiteralToJSON rewrites the small Python-literal subset Odoo uses for
// domains and contexts (single-quoted strings, True/False/None, tuples) into
// JSON. It returns an error only for syntax JSON cannot represent, such as the
// bare `uid` in a default_user_ids context; callers then fall back to textual
// comparison.
func pythonLiteralToJSON(source string) (string, error) {
	var builder strings.Builder
	for i := 0; i < len(source); i++ {
		switch source[i] {
		case '\'':
			builder.WriteByte('"')
		case '(':
			builder.WriteByte('[')
		case ')':
			builder.WriteByte(']')
		default:
			builder.WriteByte(source[i])
		}
	}
	out := builder.String()
	for _, keyword := range []struct{ python, json string }{
		{"True", "true"}, {"False", "false"}, {"None", "null"},
	} {
		out = replacePythonKeyword(out, keyword.python, keyword.json)
	}
	if !json.Valid([]byte(out)) {
		return "", fmt.Errorf("not representable as JSON")
	}
	return out, nil
}

// replacePythonKeyword substitutes a bare Python keyword, ignoring occurrences
// that are part of a longer identifier.
func replacePythonKeyword(source, keyword, replacement string) string {
	var builder strings.Builder
	for i := 0; i < len(source); {
		if strings.HasPrefix(source[i:], keyword) {
			before := byte(0)
			if i > 0 {
				before = source[i-1]
			}
			afterIndex := i + len(keyword)
			var after byte
			if afterIndex < len(source) {
				after = source[afterIndex]
			}
			if !isIdentifierByte(before) && !isIdentifierByte(after) {
				builder.WriteString(replacement)
				i = afterIndex
				continue
			}
		}
		builder.WriteByte(source[i])
		i++
	}
	return builder.String()
}

func isIdentifierByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func compactActWindowValue(value interface{}) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	text := string(encoded)
	if len(text) > 160 {
		text = text[:157] + "..."
	}
	return text
}

// ---------------------------------------------------------------------------
// ACT-001a: ir.actions.* field-surface differential.
//
// These three action models were generated against Odoo 15/16's surface. The
// pinned Odoo 18 reference declares no active on any of them, no auto_refresh
// on act_window, no condition on server, and its report.binding_model_id is a
// many2one to ir.model. godo carried those leftovers plus a report.binding_model
// char *name*, which cannot be compared field-for-field with the reference. This
// suite pins the aligned surface on both sides and records the one field that
// deliberately stays godo-only. It is read-only on both systems.
// ---------------------------------------------------------------------------

type actionFieldExpectation struct {
	field string
	// refPresent/godoPresent pin whether each side declares the field.
	refPresent  bool
	godoPresent bool
	// wantType/wantRelation are checked only on a side that declares the field.
	wantType     string
	wantRelation string
}

// actionSurfaceCases maps each action model to the fields ACT-001a aligns.
func actionSurfaceCases() map[string][]actionFieldExpectation {
	return map[string][]actionFieldExpectation{
		"ir.actions.act_window": {
			{field: "active", refPresent: false, godoPresent: false},
			{field: "auto_refresh", refPresent: false, godoPresent: false},
		},
		"ir.actions.server": {
			{field: "active", refPresent: false, godoPresent: false},
			{field: "condition", refPresent: false, godoPresent: false},
		},
		"ir.actions.report": {
			{field: "active", refPresent: false, godoPresent: false},
			// The reference replaced the legacy model-name string with a
			// many2one to ir.model; godo's binding_model char is gone.
			{field: "binding_model", refPresent: false, godoPresent: false},
			{field: "binding_model_id", refPresent: true, godoPresent: true, wantType: "many2one", wantRelation: "ir.model"},
			{field: "report_name", refPresent: true, godoPresent: true, wantType: "char"},
			// godo keeps its report body in template (TECH-004) and its report
			// identifier in report_name; the reference has no template field at
			// all, so this stays a recorded divergence rather than being folded
			// into report_name.
			{field: "template", refPresent: false, godoPresent: true, wantType: "text"},
		},
	}
}

// TestDifferentialActionFieldSurface classifies the aligned and the recorded
// fields of the three ir.actions models against the pinned reference.
func TestDifferentialActionFieldSurface(t *testing.T) {
	h := setupWindowActionXmlidHarness(t)

	for model, expectations := range actionSurfaceCases() {
		model, expectations := model, expectations
		t.Run(model, func(t *testing.T) {
			if !h.referenceHasModel(t, model) {
				t.Skipf("reference database has no %s model", model)
			}
			refFields := actionFieldSurface(t, h, "reference", model)
			godoFields := actionFieldSurface(t, h, "godo", model)

			for _, exp := range expectations {
				refField, refOK := refFields[exp.field]
				godoField, godoOK := godoFields[exp.field]

				if refOK != exp.refPresent {
					t.Errorf("%s.%s declared on reference = %v, want %v", model, exp.field, refOK, exp.refPresent)
				}
				if godoOK != exp.godoPresent {
					t.Errorf("%s.%s declared on godo = %v, want %v", model, exp.field, godoOK, exp.godoPresent)
				}
				if refOK && exp.wantType != "" {
					if got := actionFieldType(refField); got != exp.wantType {
						t.Errorf("reference %s.%s type = %q, want %q", model, exp.field, got, exp.wantType)
					}
				}
				if refOK && exp.wantRelation != "" {
					if got := actionFieldRelation(refField); got != exp.wantRelation {
						t.Errorf("reference %s.%s relation = %q, want %q", model, exp.field, got, exp.wantRelation)
					}
				}
				if godoOK && exp.wantType != "" {
					if got := actionFieldType(godoField); got != exp.wantType {
						t.Errorf("godo %s.%s type = %q, want %q", model, exp.field, got, exp.wantType)
					}
				}
				if godoOK && exp.wantRelation != "" {
					if got := actionFieldRelation(godoField); got != exp.wantRelation {
						t.Errorf("godo %s.%s relation = %q, want %q", model, exp.field, got, exp.wantRelation)
					}
				}

				switch {
				case refOK && godoOK:
					t.Logf("equivalent %s.%s", model, exp.field)
				case godoOK && !refOK:
					t.Logf("divergent (godo-only) %s.%s: the reference declares no such field", model, exp.field)
				default:
					t.Logf("equivalent absent %s.%s on both sides", model, exp.field)
				}
			}

			assertActionBindingModelTargets(t, h, model)
		})
	}
}

// actionFieldSurface runs fields_get on one action model for one side.
func actionFieldSurface(t *testing.T, h *diffHarness, side, model string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, model, "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s %s fields_get returned %#v, want an object", side, model, result)
	}
	return fields
}

// actionFieldType reads the type out of one fields_get entry.
func actionFieldType(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["type"].(string)
	return value
}

// actionFieldRelation reads the comodel out of one fields_get entry.
func actionFieldRelation(field interface{}) string {
	entry, ok := field.(map[string]interface{})
	if !ok {
		return ""
	}
	value, _ := entry["relation"].(string)
	return value
}

// assertActionBindingModelTargets confirms, on both sides, that a report's
// binding_model_id is an ir.model id whose model matches the report's own model
// rather than a bare model-name string. The leg is recorded as not comparable
// when a side genuinely has no bound report.
func assertActionBindingModelTargets(t *testing.T, h *diffHarness, model string) {
	t.Helper()
	if model != "ir.actions.report" {
		return
	}
	for _, side := range []string{"godo", "reference"} {
		records := asRecordList(t, side+" bound report search_read",
			h.callModelRPC(t, side, model, "search_read",
				[]interface{}{
					[]interface{}{[]interface{}{"binding_model_id", "!=", false}},
					[]interface{}{"id", "model", "binding_model_id"},
				}))
		if len(records) == 0 {
			t.Logf("%s: no report action sets binding_model_id; target leg not comparable", side)
			continue
		}
		record := records[0]
		pair, ok := record["binding_model_id"].([]interface{})
		if !ok || len(pair) < 2 {
			t.Errorf("%s: report %v binding_model_id = %#v, want an [id, name] pair", side, record["id"], record["binding_model_id"])
			continue
		}
		modelID := asInt64(pair[0])
		targets := asRecordList(t, side+" ir.model read",
			h.callModelRPC(t, side, "ir.model", "read",
				[]interface{}{[]interface{}{modelID}, []interface{}{"model"}}))
		if len(targets) != 1 {
			t.Errorf("%s: binding_model_id %v resolved to %d ir.model rows, want 1", side, modelID, len(targets))
			continue
		}
		got := fmt.Sprint(targets[0]["model"])
		want := fmt.Sprint(record["model"])
		if got != want {
			t.Errorf("%s: report %v binds model %q but binding_model_id points at ir.model %q", side, record["id"], want, got)
			continue
		}
		t.Logf("equivalent %s: report %v binding_model_id %v -> ir.model %q", side, record["id"], modelID, got)
	}
}
