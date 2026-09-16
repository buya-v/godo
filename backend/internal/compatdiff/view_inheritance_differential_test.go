package compatdiff

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// VIEW-002: compare a compiled inherited view with the pinned Odoo 18
// reference. The reference fixture here is a ZQ7 base form view on res.partner
// plus a ZQ7 inheriting view that exercises the three xpath positions the task
// names -- position="after" (insert vat after name), position="replace"
// (swap email for website) and position="attributes" (add readonly to phone).
//
// The reference's compiled arch was measured live before the code under test
// was written (godo_ref, get_views on the base view): fields compile to
// name, vat, website, phone(readonly="1"), city, and an empty <attribute>
// value removes the attribute (verified separately). The reference drops the
// instruction nodes and leaves the element children in place; godo must serve
// the same compiled arch.
//
// The test creates the base and inheriting views on both sides with the same
// names and arches, so the only thing that can differ is the inheritance
// merge. It compares the compiled arch element by element -- tag, attribute
// map and child order (which is field order) -- not by string equality, so
// whitespace and attribute order do not matter. Every ZQ7 view is deleted
// again on both sides, and nothing else on the shared reference is touched.
//
// This slice does not claim full Odoo parity: it covers the three positions
// below on one base model, not the whole inheritance surface.

const viewInheritanceCapability = "VIEW-002"

const (
	viewInheritanceBaseName     = "ZQ7 View Inheritance Base"
	viewInheritanceChildName    = "ZQ7 View Inheritance Child"
	viewInheritanceModel        = "res.partner"
	viewInheritanceViewType     = "form"
	viewInheritanceBasePriority = 1
)

// The base arch is deliberately plain: no reference-only fields, no
// postprocessing hooks, so a difference in the compiled result can only come
// from the inheritance merge.
const viewInheritanceBaseArch = `<form string="ZQ7 View Inheritance Base">` +
	`<sheet><group name="zq7_inherit_group">` +
	`<field name="name"/>` +
	`<field name="email"/>` +
	`<field name="phone"/>` +
	`<field name="city"/>` +
	`</group></sheet></form>`

// One xpath per position. The attributes xpath is written in the shorthand
// <field name="phone" position="attributes"> form the reference accepts.
const viewInheritanceChildArch = `<data>` +
	`<xpath expr="//field[@name='name']" position="after"><field name="vat"/></xpath>` +
	`<xpath expr="//field[@name='email']" position="replace"><field name="website"/></xpath>` +
	`<field name="phone" position="attributes"><attribute name="readonly">1</attribute></field>` +
	`</data>`

// viewInheritanceExpectedFields is the compiled field order the reference
// serves for the fixture above: vat inserted after name, website replacing
// email, phone still in place with the added attribute.
var viewInheritanceExpectedFields = []string{"name", "vat", "website", "phone", "city"}

// Attributes the reference injects during get_views postprocessing rather than
// deriving from the arch; on_change is the only one seen for this fixture.
var viewInheritanceIgnoredAttrs = map[string]bool{"on_change": true}

// viewInheritanceDatabaseForURL maps the godo server a differential targets to
// the database that server serves, so the fixture this test inserts directly is
// compiled by the same godo the test asked for it. The default :8081 server
// serves the `godo` dev database; the isolated :8082 server serves `godo_oh`.
// DB_NAME overrides the derived value.
func viewInheritanceDatabaseForURL(godoURL string) string {
	if strings.Contains(godoURL, ":8082") {
		return "godo_oh"
	}
	return "godo"
}

func TestDifferentialViewInheritanceCompiledArch(t *testing.T) {
	h := setupRecordAPIHarness(t)
	t.Logf("%s: comparing a compiled inherited res.partner form arch against the pinned reference", viewInheritanceCapability)

	ctx := h.ctx
	// The database must match the server this suite runs against, otherwise the
	// fixture rows are inserted into one database and compiled by a backend
	// reading another. Deriving the database from GODO_URL keeps the two in
	// agreement whichever server is targeted; DB_NAME still overrides it.
	godoURL := envOr("GODO_URL", "http://localhost:8081")
	dbName := envOr("DB_NAME", viewInheritanceDatabaseForURL(godoURL))
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s",
		envOr("DB_USER", "godo"), envOr("DB_PASSWORD", "godo"),
		envOr("DB_HOST", "localhost"), envOr("DB_PORT", "5434"), dbName)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("godo database %q is not reachable: %v", dbName, err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("godo database %q is not reachable: %v", dbName, err)
	}

	// Leftovers from an interrupted run are removed on both sides before the
	// fixture is built, so the test is re-runnable.
	viewInheritanceDeleteReferenceViews(t, h)
	viewInheritanceDeleteGodoViews(t, ctx, pool)

	var baseGodoID, childGodoID int64
	var baseRefID, childRefID int64

	t.Cleanup(func() {
		// Reference first: the child inherits from the base.
		if childRefID != 0 || baseRefID != 0 {
			viewInheritanceUnlinkReferenceViews(t, h, childRefID, baseRefID)
		}
		viewInheritanceDeleteGodoViews(t, ctx, pool)
	})

	// Reference side.
	baseRefID = viewInheritanceCreateReferenceView(t, h, viewInheritanceBaseName, nil)
	childRefID = viewInheritanceCreateReferenceView(t, h, viewInheritanceChildName, &baseRefID)

	// Godo side. The base is given the lowest priority of any res.partner form
	// view so godo's fields_view_get (ORDER BY priority, id LIMIT 1) selects
	// it and merges the child; the reference is fetched by explicit id.
	baseGodoID = viewInheritanceInsertGodoView(t, ctx, pool, viewInheritanceBaseName, nil, viewInheritanceBasePriority)
	childGodoID = viewInheritanceInsertGodoView(t, ctx, pool, viewInheritanceChildName, &baseGodoID, 16)
	_ = childGodoID

	referenceArch := viewInheritanceReferenceCompiledArch(t, h, baseRefID)
	godoArch := viewInheritanceGodoCompiledArch(t, h, baseGodoID)

	referenceRoot := parseViewArchElement(t, "reference", referenceArch)
	godoRoot := parseViewArchElement(t, "godo", godoArch)

	// Pin the reference compilation first: if the reference stops producing the
	// documented result, the fixture moved and the comparison would be against
	// the wrong thing.
	referenceFields := viewInheritanceFieldElements(referenceRoot)
	var referenceOrder []string
	for _, field := range referenceFields {
		referenceOrder = append(referenceOrder, field.Attrs["name"])
	}
	if !viewInheritanceEqualStrings(referenceOrder, viewInheritanceExpectedFields) {
		t.Fatalf("reference compiled field order = %v, want %v (arch: %s)", referenceOrder, viewInheritanceExpectedFields, referenceArch)
	}
	for _, field := range referenceFields {
		if field.Attrs["name"] != "phone" {
			continue
		}
		if got := field.Attrs["readonly"]; got != "1" {
			t.Fatalf("reference phone readonly attribute = %q, want \"1\" (arch: %s)", got, referenceArch)
		}
	}
	if viewInheritanceHasField(referenceRoot, "email") {
		t.Fatalf("reference still compiled the replaced email field (arch: %s)", referenceArch)
	}

	// The actual differential: godo's compiled arch must match the reference's
	// element for element.
	compareViewArchElements(t, "form", referenceRoot, godoRoot)

	godoFields := viewInheritanceFieldElements(godoRoot)
	var godoOrder []string
	for _, field := range godoFields {
		godoOrder = append(godoOrder, field.Attrs["name"])
	}
	if !viewInheritanceEqualStrings(godoOrder, viewInheritanceExpectedFields) {
		t.Errorf("godo compiled field order = %v, want %v (arch: %s)", godoOrder, viewInheritanceExpectedFields, godoArch)
	}
	t.Logf("%s: godo compiled arch matches the reference element for element (fields %v)", viewInheritanceCapability, godoOrder)
}

// viewInheritanceCreateReferenceView creates a ZQ7 ir.ui.view on the pinned
// reference and returns its id. A non-nil inheritID makes it an extension.
func viewInheritanceCreateReferenceView(t *testing.T, h *diffHarness, name string, inheritID *int64) int64 {
	t.Helper()
	values := map[string]interface{}{
		"name":  name,
		"model": viewInheritanceModel,
		"type":  viewInheritanceViewType,
		"arch":  viewInheritanceBaseArch,
	}
	if name == viewInheritanceChildName {
		values["arch"] = viewInheritanceChildArch
	}
	if inheritID != nil {
		values["inherit_id"] = *inheritID
		values["mode"] = "extension"
	}
	var id int64
	if err := h.odoo.ExecuteKW(h.ctx, "ir.ui.view", "create", []interface{}{values}, nil, &id); err != nil {
		t.Fatalf("reference create view %q failed: %v", name, err)
	}
	return id
}

// viewInheritanceDeleteReferenceViews removes any pre-existing ZQ7 fixture
// views (child before base) from the shared reference.
func viewInheritanceDeleteReferenceViews(t *testing.T, h *diffHarness) {
	t.Helper()
	ids := viewInheritanceReferenceViewIDs(t, h)
	if len(ids) == 0 {
		return
	}
	viewInheritanceUnlinkReferenceViews(t, h, ids[viewInheritanceChildName], ids[viewInheritanceBaseName])
}

func viewInheritanceReferenceViewIDs(t *testing.T, h *diffHarness) map[string]int64 {
	t.Helper()
	var records []map[string]interface{}
	domain := []interface{}{[]interface{}{"name", "in", []interface{}{viewInheritanceBaseName, viewInheritanceChildName}}}
	if err := h.odoo.ExecuteKW(h.ctx, "ir.ui.view", "search_read",
		[]interface{}{domain, []interface{}{"id", "name"}}, nil, &records); err != nil {
		t.Fatalf("reference search_read of ZQ7 view leftovers failed: %v", err)
	}
	ids := map[string]int64{}
	for _, record := range records {
		name, _ := record["name"].(string)
		id, _ := record["id"].(float64)
		ids[name] = int64(id)
	}
	return ids
}

// viewInheritanceUnlinkReferenceViews deletes the child first and then the
// base, so neither the FK nor a missing-child race aborts the cleanup.
func viewInheritanceUnlinkReferenceViews(t *testing.T, h *diffHarness, childID, baseID int64) {
	t.Helper()
	if childID == 0 {
		if ids := viewInheritanceReferenceViewIDs(t, h); len(ids) > 0 {
			childID = ids[viewInheritanceChildName]
			baseID = ids[viewInheritanceBaseName]
		}
	}
	for _, id := range []int64{childID, baseID} {
		if id == 0 {
			continue
		}
		var ok bool
		if err := h.odoo.ExecuteKW(h.ctx, "ir.ui.view", "unlink", []interface{}{[]interface{}{id}}, nil, &ok); err != nil {
			t.Errorf("reference unlink of ZQ7 view %d failed: %v", id, err)
		}
	}
}

// viewInheritanceInsertGodoView writes an ir.ui.view row directly: godo has no
// model endpoint for ir.ui.view, and this mirror is the only way to put the
// identical fixture on the godo side. The test DB is the isolated one the
// backend under test serves.
func viewInheritanceInsertGodoView(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string, inheritID *int64, priority int) int64 {
	t.Helper()
	arch := viewInheritanceBaseArch
	if name == viewInheritanceChildName {
		arch = viewInheritanceChildArch
	}
	var id int64
	err := pool.QueryRow(ctx, `INSERT INTO ir_ui_view (name, model, type, arch, inherit_id, priority, active)
		VALUES ($1, $2, $3, $4, $5, $6, true) RETURNING id`,
		name, viewInheritanceModel, viewInheritanceViewType, arch, inheritID, priority).Scan(&id)
	if err != nil {
		t.Fatalf("godo insert view %q failed: %v", name, err)
	}
	return id
}

func viewInheritanceDeleteGodoViews(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `DELETE FROM ir_ui_view WHERE name = ANY($1)`,
		[]string{viewInheritanceChildName, viewInheritanceBaseName}); err != nil {
		t.Errorf("godo delete of ZQ7 views failed: %v", err)
	}
}

// viewInheritanceReferenceCompiledArch calls get_views on the base view id and
// returns the compiled arch the reference serves.
func viewInheritanceReferenceCompiledArch(t *testing.T, h *diffHarness, baseID int64) string {
	t.Helper()
	result, rpcErr, err := h.odooExecuteKW(t, viewInheritanceModel, "get_views",
		[]interface{}{[]interface{}{[]interface{}{baseID, viewInheritanceViewType}}}, nil)
	if err != nil {
		t.Fatalf("reference get_views failed: %v", err)
	}
	if rpcErr != nil {
		t.Fatalf("reference get_views returned an error: %+v", rpcErr)
	}
	arch := viewInheritanceFindArch(result)
	if arch == "" {
		t.Fatalf("reference get_views result had no arch: %#v", result)
	}
	return arch
}

// viewInheritanceGodoCompiledArch calls godo's JSON-RPC get_views and returns
// the compiled arch. godo (like the reference) resolves fields_view_get at
// read time, so the base view's stored arch is merged with its child.
func viewInheritanceGodoCompiledArch(t *testing.T, h *diffHarness, baseID int64) string {
	t.Helper()
	result, rpcErr, err := h.godoExecuteKW(t, viewInheritanceModel, "get_views",
		[]interface{}{[]interface{}{[]interface{}{baseID, viewInheritanceViewType}}}, nil)
	if err != nil {
		t.Fatalf("godo get_views request failed: %v", err)
	}
	if rpcErr != nil {
		t.Fatalf("godo get_views returned an error (the inheritance merge failed): %+v", rpcErr)
	}
	arch := viewInheritanceFindArch(result)
	if arch == "" {
		t.Fatalf("godo get_views result had no arch: %#v", result)
	}
	return arch
}

// viewInheritanceFindArch walks a decoded get_views result for the first
// "arch" string, tolerating the reference's {views: {id: {arch}}} and godo's
// {fields_views: {type: {arch}}} envelopes.
func viewInheritanceFindArch(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return ""
	case map[string]interface{}:
		if arch, ok := typed["arch"].(string); ok && arch != "" {
			return arch
		}
		for _, nested := range typed {
			if arch := viewInheritanceFindArch(nested); arch != "" {
				return arch
			}
		}
	case []interface{}:
		for _, nested := range typed {
			if arch := viewInheritanceFindArch(nested); arch != "" {
				return arch
			}
		}
	}
	return ""
}

// viewArchElement is the parsed form of a compiled arch. Only tags,
// attributes and child order are kept, so the comparison ignores whitespace
// and attribute ordering.
type viewArchElement struct {
	Tag      string
	Attrs    map[string]string
	Children []*viewArchElement
}

func parseViewArchElement(t *testing.T, label, arch string) *viewArchElement {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(arch))
	decoder.Strict = false
	var root *viewArchElement
	var stack []*viewArchElement
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			attrs := map[string]string{}
			for _, attr := range element.Attr {
				attrs[attr.Name.Local] = attr.Value
			}
			node := &viewArchElement{Tag: element.Name.Local, Attrs: attrs}
			if len(stack) == 0 {
				if root == nil {
					root = node
				}
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil {
		t.Fatalf("%s arch did not parse as XML: %s", label, arch)
	}
	return root
}

// compareViewArchElements compares two compiled arches element by element:
// tag, attributes and child order. A differing child count or tag stops that
// branch, because the remaining positions no longer line up.
func compareViewArchElements(t *testing.T, path string, reference, godo *viewArchElement) {
	t.Helper()
	if reference.Tag != godo.Tag {
		t.Errorf("%s: tag differs: reference <%s> vs godo <%s>", path, reference.Tag, godo.Tag)
		return
	}
	for name, want := range reference.Attrs {
		if viewInheritanceIgnoredAttrs[name] {
			continue
		}
		if got := godo.Attrs[name]; got != want {
			t.Errorf("%s <%s>: attribute %s = %q, want %q (reference)", path, reference.Tag, name, got, want)
		}
	}
	for name, got := range godo.Attrs {
		if viewInheritanceIgnoredAttrs[name] {
			continue
		}
		if _, ok := reference.Attrs[name]; !ok {
			t.Errorf("%s <%s>: godo adds attribute %s=%q the reference does not set", path, reference.Tag, name, got)
		}
	}
	if len(reference.Children) != len(godo.Children) {
		t.Errorf("%s <%s>: child count = %d, want %d", path, reference.Tag, len(godo.Children), len(reference.Children))
		return
	}
	for i := range reference.Children {
		compareViewArchElements(t, fmt.Sprintf("%s/%s[%d]", path, reference.Tag, i), reference.Children[i], godo.Children[i])
	}
}

// viewInheritanceFieldElements returns every <field> node in document order.
func viewInheritanceFieldElements(root *viewArchElement) []*viewArchElement {
	var fields []*viewArchElement
	var walk func(*viewArchElement)
	walk = func(node *viewArchElement) {
		if node.Tag == "field" {
			fields = append(fields, node)
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return fields
}

func viewInheritanceHasField(root *viewArchElement, name string) bool {
	for _, field := range viewInheritanceFieldElements(root) {
		if field.Attrs["name"] == name {
			return true
		}
	}
	return false
}

func viewInheritanceEqualStrings(a, b []string) bool {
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
