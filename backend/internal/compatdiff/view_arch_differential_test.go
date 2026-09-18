package compatdiff

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// VIEW-001: the res.partner list, form and search arches godo serves must show
// every field the pinned Odoo 18 reference view shows that godo's model also
// registers. The reference is fetched with get_views -- Odoo 18 removed
// fields_view_get, see REF-001 -- and godo through its /api/v1/views endpoint.
//
// The reference arch is pinned by content: if the shared reference gains a view
// change, the pinned set below fails and the fixture must be re-captured. The
// recorded differences at the bottom are the fields that legitimately differ,
// either because godo does not register them (mobile, category_id, ...) or
// because REF-001 records a generation rename (street vs the address field).
// country_id is no longer one of them: REF-001d registers it and migration
// 000009 names it in the list/form/kanban arches, so the only country field
// still differing is godo's legacy `country` char, which the reference has no
// counterpart for and which REF-001d deliberately leaves untouched.
//
// Nothing is created on either side, so there is nothing to clean up in the
// shared reference database.

const view001Capability = "VIEW-001"

var view001FieldName = regexp.MustCompile(`<field\b[^>]*\bname="([^"]+)"`)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref,
// commit 4cadc97d per reference/odoo-18.commit) via res.partner.get_views.
var (
	view001ReferenceListFields = []string{
		"category_id", "city", "company_id", "complete_name", "country_id",
		"display_name", "email", "mobile", "phone", "state_id", "street",
		"user_id", "vat",
	}
	view001ReferenceFormFields = []string{
		"active", "active_lang_count", "avatar_128", "category_id", "child_ids",
		"city", "color", "comment", "company_id", "company_name",
		"company_registry", "company_registry_label", "company_type", "country_id",
		"email", "function", "image_1920", "industry_id", "is_company", "lang",
		"mobile", "name", "parent_id", "phone", "ref",
		"same_company_registry_partner_id", "same_vat_partner_id", "state_id",
		"street", "street2", "title", "type", "user_id", "user_ids", "vat",
		"vat_label", "website", "zip",
	}
	view001ReferenceSearchFields = []string{
		"category_id", "email", "name", "parent_id", "phone", "user_id",
	}
	// VIEW-003: the reference also defines a kanban arch for res.partner. Its
	// top-level declared set, read live from godo_ref_apps with get_views. The
	// base reference (godo_ref, no mail/crm/sale) serves only the core fields,
	// so the mail/sale/crm counters below only exist on the apps reference,
	// which is what TestDifferentialViewArchResPartnerKanban compares.
	view001ReferenceKanbanFields = []string{
		"active", "activity_ids", "avatar_128", "category_id", "city",
		"country_id", "display_name", "email", "function", "is_company",
		"meeting_count", "opportunity_count", "parent_id", "sale_order_count",
	}
)

// godo sets after VIEW-001, in the order a user sees them.
var (
	view001GodoListFields = []string{
		"active", "city", "company_id", "complete_name", "country",
		"country_id", "create_date", "display_name", "email", "is_company",
		"name", "phone", "state_id", "vat", "write_date",
	}
	view001GodoFormFields = []string{
		"active", "city", "company_id", "company_name", "company_registry",
		"country_id", "email", "industry_id", "is_company", "name", "parent_id",
		"phone", "ref", "state_id", "type", "vat", "website",
	}
	view001GodoSearchFields = []string{
		"name", "parent_id", "email", "phone",
	}
	view001GodoKanbanFields = []string{
		"active", "city", "country", "country_id", "display_name", "email",
		"is_company", "opportunity_count", "parent_id",
	}
)

// Recorded differences: reference fields godo cannot show because its model
// does not register them, and godo view columns the reference arch does not
// declare (audit columns, godo extensions).
var (
	view001ListReferenceOnly = []string{
		"category_id", "mobile",
		"street", "user_id",
	}
	view001ListGodoOnly = []string{
		"active", "country", "create_date", "is_company", "name", "write_date",
	}
	// view001ListDefaultVisible is the reference list's default-visible columns
	// in arch order, restricted to the fields godo registers. It must equal both
	// the reference arch's default and godo's served default. Comparing field
	// names alone let godo pass while showing columns the reference hides by
	// default (the class of bug fixed for sale.order in a0d10ed and for
	// stock.picking/project.task in 79849ab).
	view001ListDefaultVisible = []string{
		"display_name", "phone", "email", "city", "country_id", "company_id",
	}
	view001FormReferenceOnly = []string{
		"active_lang_count", "avatar_128", "category_id", "child_ids", "color",
		"comment", "company_registry_label",
		"company_type", "function", "image_1920",
		"lang", "mobile", "same_company_registry_partner_id",
		"same_vat_partner_id", "street", "street2", "title",
		"user_id", "user_ids", "vat_label", "zip",
	}
	view001FormGodoOnly        = []string{}
	view001SearchReferenceOnly = []string{"category_id", "user_id"}
	view001SearchGodoOnly      = []string{}
	// VIEW-003 kanban: the reference names card fields godo does not register
	// (the mail-backed activity_ids, the avatar/category/function/counter
	// helpers); godo still carries the legacy `country` char the reference does
	// not name, alongside the country_id relation added by REF-001d.
	view001KanbanReferenceOnly = []string{
		"activity_ids", "avatar_128", "category_id", "function",
		"meeting_count", "sale_order_count",
	}
	view001KanbanGodoOnly = []string{"country"}
)

// TestDifferentialViewArchResPartner pins the differential arch comparison for
// res.partner list, form and search. The reference's kanban arch needs the mail
// and sale/crm modules, so it is pinned separately by
// TestDifferentialViewArchResPartnerKanban against godo_ref_apps (VIEW-003).
func TestDifferentialViewArchResPartner(t *testing.T) {
	h := setupRecordAPIHarness(t)
	t.Logf("%s: comparing res.partner list/form/search arches against the pinned reference", view001Capability)

	viewTypes := []struct {
		name           string
		reference      []string
		godo           []string
		referenceOnly  []string
		godoOnly       []string
		defaultVisible []string
	}{
		{"list", view001ReferenceListFields, view001GodoListFields, view001ListReferenceOnly, view001ListGodoOnly, view001ListDefaultVisible},
		{"form", view001ReferenceFormFields, view001GodoFormFields, view001FormReferenceOnly, view001FormGodoOnly, nil},
		{"search", view001ReferenceSearchFields, view001GodoSearchFields, view001SearchReferenceOnly, view001SearchGodoOnly, nil},
	}

	registry := view001RegistryFieldNames(t, h, "res.partner")
	if len(registry) == 0 {
		t.Fatalf("godo fields_get returned no res.partner fields")
	}

	for _, vt := range viewTypes {
		t.Run(vt.name, func(t *testing.T) {
			referenceFields := view001ReferenceArchFields(t, h, "res.partner", vt.name)
			godoFields := view001GodoArchFields(t, h, "res.partner", vt.name)

			if diff := view001DiffSorted(referenceFields, vt.reference); len(diff) != 0 {
				t.Fatalf("reference %s arch fields drift from the pinned Odoo 18 reference: %v", vt.name, diff)
			}
			if diff := view001DiffSorted(godoFields, vt.godo); len(diff) != 0 {
				t.Fatalf("godo %s arch fields changed: %v", vt.name, diff)
			}

			// The recorded differential: the exact fields each side shows that
			// the other does not. This is the VIEW-001 ledger evidence.
			if got := view001SortedDiff(referenceFields, godoFields); !view001Equal(got, vt.referenceOnly) {
				t.Errorf("%s reference-only fields = %v, want %v", vt.name, got, vt.referenceOnly)
			}
			if got := view001SortedDiff(godoFields, referenceFields); !view001Equal(got, vt.godoOnly) {
				t.Errorf("%s godo-only fields = %v, want %v", vt.name, got, vt.godoOnly)
			}

			// A list's columns are only equivalent if the same fields show by
			// default, in the same order. See view001ListDefaultVisible.
			if vt.name == "list" {
				arch := view001ReferenceArch(t, h, "res.partner", "list")
				if got := view001ReferenceDefaultVisible(t, arch, registry); !view001Equal(got, vt.defaultVisible) {
					t.Errorf("list reference default-visible columns = %v, want %v", got, vt.defaultVisible)
				}
				if got := view001GodoDefaultVisible(t, h, "res.partner", registry); !view001Equal(got, vt.defaultVisible) {
					t.Errorf("list godo default-visible columns = %v, want reference %v", got, vt.defaultVisible)
				}
			}

			// Every field godo's arch names must exist in its registry,
			// otherwise the view silently renders a dangling name.
			for _, name := range godoFields {
				if _, ok := registry[name]; !ok {
					t.Errorf("godo %s arch names unregistered field %q", vt.name, name)
				}
			}

			// Conversely, any field the reference shows that godo does
			// register must be shown by godo. This is the gap VIEW-001 closes.
			for _, name := range referenceFields {
				if _, ok := registry[name]; !ok {
					continue
				}
				if !view001Contains(godoFields, name) {
					t.Errorf("godo %s arch omits registered reference field %q", vt.name, name)
				}
			}
		})
	}

	t.Run("relation-propagation", func(t *testing.T) {
		want := map[string]map[string]string{
			"list": {"company_id": "res.company"},
			"form": {"company_id": "res.company", "parent_id": "res.partner"},
		}
		for viewType, relations := range want {
			for name, relation := range relations {
				field := view001GodoArchField(t, h, "res.partner", viewType, name)
				if field.Relation != relation {
					t.Errorf("godo %s %s relation = %q, want %q", viewType, name, field.Relation, relation)
				}
			}
		}
	})
}

// TestDifferentialViewArchResPartnerKanban pins the res.partner kanban arch
// against godo_ref_apps, the reference that has the mail, crm and sale modules
// installed. The base harness reference (godo_ref) serves a reduced kanban with
// no activity/counter fields, so the VIEW-003 kanban comparison lives here.
func TestDifferentialViewArchResPartnerKanban(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("VIEW-003: comparing the res.partner kanban arch against the pinned Odoo 18 apps reference")

	referenceFields := view001ReferenceArchFields(t, h, "res.partner", "kanban")
	godoFields := view001GodoArchFields(t, h, "res.partner", "kanban")

	if diff := view001DiffSorted(referenceFields, view001ReferenceKanbanFields); len(diff) != 0 {
		t.Fatalf("reference kanban arch fields drift from the pinned Odoo 18 reference: %v", diff)
	}
	if diff := view001DiffSorted(godoFields, view001GodoKanbanFields); len(diff) != 0 {
		t.Fatalf("godo kanban arch fields changed: %v", diff)
	}

	if got := view001SortedDiff(referenceFields, godoFields); !view001Equal(got, view001KanbanReferenceOnly) {
		t.Errorf("kanban reference-only fields = %v, want %v", got, view001KanbanReferenceOnly)
	}
	if got := view001SortedDiff(godoFields, referenceFields); !view001Equal(got, view001KanbanGodoOnly) {
		t.Errorf("kanban godo-only fields = %v, want %v", got, view001KanbanGodoOnly)
	}

	registry := view001RegistryFieldNames(t, h, "res.partner")
	if len(registry) == 0 {
		t.Fatalf("godo fields_get returned no res.partner fields")
	}
	for _, name := range godoFields {
		if _, ok := registry[name]; !ok {
			t.Errorf("godo kanban arch names unregistered field %q", name)
		}
	}
	for _, name := range referenceFields {
		if _, ok := registry[name]; !ok {
			continue
		}
		if !view001Contains(godoFields, name) {
			t.Errorf("godo kanban arch omits registered reference field %q", name)
		}
	}
}

type view001Field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Relation string `json:"relation"`
	Visible  bool   `json:"visible"`
	// VIEW-001a: the raw visibility modifiers godo's view endpoint serves.
	Optional        *string `json:"optional"`
	Invisible       string  `json:"invisible"`
	ColumnInvisible string  `json:"column_invisible"`
}

type view001ViewResponse struct {
	Name   string         `json:"name"`
	Fields []view001Field `json:"fields"`
}

func view001ReferenceArchFields(t *testing.T, h *diffHarness, model, viewType string) []string {
	t.Helper()
	return view001ArchFieldNames(view001ReferenceArch(t, h, model, viewType))
}

// view001ReferenceArch fetches the raw arch the pinned reference serves for one
// model/view, through get_views (Odoo 18 removed fields_view_get, see REF-001).
func view001ReferenceArch(t *testing.T, h *diffHarness, model, viewType string) string {
	t.Helper()
	args := []interface{}{[]interface{}{[]interface{}{false, viewType}}}
	var result map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, model, "get_views", args, nil, &result); err != nil {
		t.Fatalf("reference get_views(%s/%s) failed: %v", model, viewType, err)
	}
	views, ok := result["views"].(map[string]interface{})
	if !ok {
		t.Fatalf("reference get_views(%s/%s) returned no views object: %#v", model, viewType, result)
	}
	entry, ok := views[viewType].(map[string]interface{})
	if !ok {
		t.Fatalf("reference get_views(%s/%s) returned no %s view: %#v", model, viewType, viewType, views)
	}
	arch, _ := entry["arch"].(string)
	if strings.TrimSpace(arch) == "" {
		t.Fatalf("reference get_views(%s/%s) returned an empty arch", model, viewType)
	}
	return arch
}

func view001GodoArchFields(t *testing.T, h *diffHarness, model, viewType string) []string {
	t.Helper()
	response := view001GodoArch(t, h, model, viewType)
	names := make([]string, 0, len(response.Fields))
	for _, field := range response.Fields {
		names = append(names, field.Name)
	}
	return names
}

func view001GodoArchField(t *testing.T, h *diffHarness, model, viewType, name string) view001Field {
	t.Helper()
	for _, field := range view001GodoArch(t, h, model, viewType).Fields {
		if field.Name == name {
			return field
		}
	}
	t.Fatalf("godo %s/%s arch has no field %q", model, viewType, name)
	return view001Field{}
}

func view001GodoArch(t *testing.T, h *diffHarness, model, viewType string) view001ViewResponse {
	t.Helper()
	var response view001ViewResponse
	path := fmt.Sprintf("/api/v1/views/%s/%s", model, viewType)
	if err := h.godo.ModelRequest(h.ctx, http.MethodGet, path, nil, &response); err != nil {
		t.Fatalf("godo view endpoint %s failed: %v", path, err)
	}
	if strings.TrimSpace(response.Name) == "" {
		t.Fatalf("godo view endpoint %s returned no view name", path)
	}
	return response
}

// view001RegistryFieldNames returns the fields godo's model declares over the
// same JSON-RPC surface a client uses for fields_get.
func view001RegistryFieldNames(t *testing.T, h *diffHarness, model string) map[string]bool {
	t.Helper()
	raw, err := h.godoRPC(t, model, "fields_get", []interface{}{}, nil)
	if err != nil {
		t.Fatalf("godo fields_get(%s) failed: %v", model, err)
	}
	fields, ok := raw.(map[string]interface{})
	if !ok {
		t.Fatalf("godo fields_get returned %T, want an object", raw)
	}
	names := make(map[string]bool, len(fields))
	for name := range fields {
		names[name] = true
	}
	return names
}

func view001ArchFieldNames(arch string) []string {
	matches := view001FieldName.FindAllStringSubmatch(arch, -1)
	seen := make(map[string]bool, len(matches))
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		name := match[1]
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// view001DiffSorted reports, sorted, the entries of got that are missing from
// want, or that appear extra, i.e. a symmetric difference used to assert a
// pinned set.
func view001DiffSorted(got, want []string) []string {
	wantSet := make(map[string]bool, len(want))
	for _, name := range want {
		wantSet[name] = true
	}
	gotSet := make(map[string]bool, len(got))
	for _, name := range got {
		gotSet[name] = true
	}
	var diff []string
	for name := range gotSet {
		if !wantSet[name] {
			diff = append(diff, name)
		}
	}
	for name := range wantSet {
		if !gotSet[name] {
			diff = append(diff, name)
		}
	}
	sort.Strings(diff)
	return diff
}

func view001SortedDiff(a, b []string) []string {
	bSet := make(map[string]bool, len(b))
	for _, name := range b {
		bSet[name] = true
	}
	var diff []string
	for _, name := range a {
		if !bSet[name] {
			diff = append(diff, name)
		}
	}
	sort.Strings(diff)
	return diff
}

func view001Equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func view001Contains(haystack []string, needle string) bool {
	for _, name := range haystack {
		if name == needle {
			return true
		}
	}
	return false
}
