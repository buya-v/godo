package jsonrpc

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// wireRelationTestRegistry builds two related models so the conversion helpers can be
// exercised without a database: a parent whose name labels a child's
// parent_id, and a child carrying a set many2one, a nullable char and a
// nullable many2many.
func wireRelationTestRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	parent := registry.NewModel("x.wire.parent", "x_wire_parent", "Wire Parent", "", map[string]*registry.Field{
		"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"note":      registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "x.wire.parent", "", "", "", nil),
		"tags":      registry.NewField("tags", "many2many", "Tags", false, false, false, "x.wire.tag", "", "", "", nil),
		"children":  registry.NewField("children", "one2many", "Children", false, false, false, "x.wire.child", "", "", "", nil),
	})
	child := registry.NewModel("x.wire.child", "x_wire_child", "Wire Child", "", map[string]*registry.Field{
		"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"note":      registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "x.wire.parent", "", "", "", nil),
		"tags":      registry.NewField("tags", "many2many", "Tags", false, false, false, "x.wire.tag", "", "", "", nil),
	})
	for _, model := range []*registry.Model{parent, child} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}
	return reg
}

func TestApplyRelationalFieldsConvertsPairsAndNulls(t *testing.T) {
	reg := wireRelationTestRegistry(t)
	parentDef, _ := reg.Get("x.wire.parent")

	record := map[string]interface{}{
		"name":      "Child",
		"parent_id": int64(7),
		"note":      nil,
		"tags":      nil,
		"children": []map[string]interface{}{
			{"parent_id": int64(9), "note": nil},
		},
	}
	labels := map[string]map[int64]string{"x.wire.parent": {7: "Seven", 9: "Nine"}}

	applyRelationalFields(reg, parentDef, record, labels)

	if got := record["parent_id"]; fmt.Sprint(got) != fmt.Sprint([]interface{}{int64(7), "Seven"}) {
		t.Errorf("parent_id = %#v, want [7 Seven]", got)
	}
	if record["note"] != false {
		t.Errorf("null char note = %#v, want false", record["note"])
	}
	if got, ok := record["tags"].([]interface{}); !ok || len(got) != 0 {
		t.Errorf("null many2many tags = %#v, want []", record["tags"])
	}
	children := record["children"].([]map[string]interface{})
	if got := children[0]["parent_id"]; fmt.Sprint(got) != fmt.Sprint([]interface{}{int64(9), "Nine"}) {
		t.Errorf("nested parent_id = %#v, want [9 Nine]", got)
	}
	if children[0]["note"] != false {
		t.Errorf("nested null char = %#v, want false", children[0]["note"])
	}
}

func TestApplyRelationalFieldsEmptyMany2oneIsFalse(t *testing.T) {
	reg := wireRelationTestRegistry(t)
	childDef, _ := reg.Get("x.wire.child")

	record := map[string]interface{}{"parent_id": nil}
	applyRelationalFields(reg, childDef, record, nil)
	if record["parent_id"] != false {
		t.Fatalf("empty many2one = %#v, want false", record["parent_id"])
	}
}

func TestApplyRelationalFieldsIsIdempotent(t *testing.T) {
	reg := wireRelationTestRegistry(t)
	childDef, _ := reg.Get("x.wire.child")

	record := map[string]interface{}{"parent_id": int64(7), "note": nil}
	labels := map[string]map[int64]string{"x.wire.parent": {7: "Seven"}}
	applyRelationalFields(reg, childDef, record, labels)
	first := fmt.Sprint(record)
	applyRelationalFields(reg, childDef, record, labels)
	if fmt.Sprint(record) != first {
		t.Fatalf("second pass changed the record: %v -> %v", first, record)
	}
}

func TestCollectRelationalIDsRecordsEveryRelation(t *testing.T) {
	reg := wireRelationTestRegistry(t)
	parentDef, _ := reg.Get("x.wire.parent")

	ids := map[string][]int64{}
	collectRelationalIDs(reg, parentDef, map[string]interface{}{
		"parent_id": int64(3),
		"children": []map[string]interface{}{
			{"parent_id": int64(4)},
			{"parent_id": int64(4)},
		},
	}, ids)

	if len(ids["x.wire.parent"]) != 3 {
		t.Fatalf("collected %v, want three ids before dedup", ids["x.wire.parent"])
	}
	if got := uniqueIDs(ids["x.wire.parent"]); len(got) != 2 {
		t.Fatalf("uniqueIDs = %v, want two ids", got)
	}
}

func TestEmptyWireValue(t *testing.T) {
	cases := map[string]string{
		"one2many":  "[]",
		"many2many": "[]",
		"integer":   "0",
		"float":     "0",
		"char":      "false",
		"many2one":  "false",
		"date":      "false",
		"datetime":  "false",
		"selection": "false",
	}
	for fieldType, want := range cases {
		if got := fmt.Sprint(emptyWireValue(fieldType)); got != want {
			t.Errorf("emptyWireValue(%q) = %s, want %s", fieldType, got, want)
		}
	}
}

// TestEmptyWireValueForActionWindowContext pins the one null field whose
// reference form is not False: Odoo's ir.actions.act_window.context is required
// with default "{}", so an action stored without a context reads back "{}". Its
// nullable sibling domain still reads False, and a context on any other model
// keeps False -- the override is scoped to the window action.
func TestEmptyWireValueForActionWindowContext(t *testing.T) {
	reg := registry.NewRegistry()
	action := registry.NewModel("ir.actions.act_window", "ir_actions_act_window", "Window Action", "", map[string]*registry.Field{
		"context": registry.NewField("context", "text", "Context", false, false, true, "", "", "", "", nil),
		"domain":  registry.NewField("domain", "text", "Domain", false, false, true, "", "", "", "", nil),
	})
	other := registry.NewModel("x.wire.other", "x_wire_other", "Other", "", map[string]*registry.Field{
		"context": registry.NewField("context", "text", "Context", false, false, true, "", "", "", "", nil),
	})
	for _, model := range []*registry.Model{action, other} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	actionDef, _ := reg.Get("ir.actions.act_window")
	record := map[string]interface{}{"context": nil, "domain": nil}
	applyRelationalFields(reg, actionDef, record, nil)
	if record["context"] != "{}" {
		t.Errorf("null ir.actions.act_window context = %#v, want \"{}\"", record["context"])
	}
	if record["domain"] != false {
		t.Errorf("null ir.actions.act_window domain = %#v, want false", record["domain"])
	}

	if got := emptyWireValueFor(other, "context", "text"); got != false {
		t.Errorf("null context on a non-action model = %#v, want false", got)
	}
}

func TestNormalizeMany2oneWriteValuesUnwrapsPair(t *testing.T) {
	reg := wireRelationTestRegistry(t)
	childDef, _ := reg.Get("x.wire.child")

	values := map[string]interface{}{
		"name":      "Child",
		"parent_id": []interface{}{int64(7), "Seven"},
		"note":      []interface{}{int64(7), "Seven"},
	}
	normalizeMany2oneWriteValues(childDef, values)

	if got, ok := values["parent_id"].(int64); !ok || got != 7 {
		t.Errorf("pair parent_id = %#v, want int64 7", values["parent_id"])
	}
	if _, ok := values["note"].([]interface{}); !ok {
		t.Errorf("non-many2one note was rewritten: %#v", values["note"])
	}

	values = map[string]interface{}{
		"parent_id": int64(8),
		"name":      "Bare",
	}
	normalizeMany2oneWriteValues(childDef, values)
	if got, ok := values["parent_id"].(int64); !ok || got != 8 {
		t.Errorf("bare id parent_id = %#v, want int64 8", values["parent_id"])
	}

	values = map[string]interface{}{"parent_id": false}
	normalizeMany2oneWriteValues(childDef, values)
	if values["parent_id"] != false {
		t.Errorf("false parent_id = %#v, want false", values["parent_id"])
	}
}

// uniqueWireTableName avoids collisions between concurrent test binaries while
// keeping the identifier SQL-safe.
func uniqueWireTableName(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// TestFormatRelationalFieldsBatchesLabelReads proves the many2one conversion is
// driven by one read per relation rather than one per row: two children sharing
// a parent must resolve their label with a single query against the parent
// table. It also pins the set/empty many2one and null char wire values.
func TestFormatRelationalFieldsBatchesLabelReads(t *testing.T) {
	ctx := context.Background()

	var mu sync.Mutex
	var queries []string
	pool := testutil.SharedTestDBWithQueryObserver(t, func(sql string) {
		mu.Lock()
		queries = append(queries, sql)
		mu.Unlock()
	})

	parentTable := uniqueWireTableName("wire_it_parent")
	childTable := uniqueWireTableName("wire_it_child")
	if _, err := pool.Exec(ctx, fmt.Sprintf(
		`CREATE TABLE %s (id serial PRIMARY KEY, name text, note text, parent_id integer)`, parentTable)); err != nil {
		t.Fatalf("create parent table: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(
		`CREATE TABLE %s (id serial PRIMARY KEY, name text, note text, parent_id integer)`, childTable)); err != nil {
		t.Fatalf("create child table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, childTable))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, parentTable))
	})

	reg := registry.NewRegistry()
	parentModel := registry.NewModel("x.wire.itparent", parentTable, "Parent", "", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"note": registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil),
	})
	childModel := registry.NewModel("x.wire.itchild", childTable, "Child", "", map[string]*registry.Field{
		"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"note":      registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "x.wire.itparent", "", "", "", nil),
	})
	for _, model := range []*registry.Model{parentModel, childModel} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	var parentID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s (name) VALUES ('Root') RETURNING id`, parentTable)).Scan(&parentID); err != nil {
		t.Fatalf("insert parent: %v", err)
	}
	var childIDs []int64
	for _, name := range []string{"One", "Two"} {
		var id int64
		if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s (name, parent_id) VALUES ($1, $2) RETURNING id`, childTable), name, parentID).Scan(&id); err != nil {
			t.Fatalf("insert child %s: %v", name, err)
		}
		childIDs = append(childIDs, id)
	}

	records, err := operations.Read(ctx, pool, reg, "x.wire.itchild", childTable, childIDs, []string{"id", "name", "parent_id", "note"})
	if err != nil {
		t.Fatalf("read children: %v", err)
	}

	mu.Lock()
	queries = nil
	mu.Unlock()

	if err := formatRelationalFields(ctx, pool, reg, childModel, records); err != nil {
		t.Fatalf("formatRelationalFields: %v", err)
	}

	mu.Lock()
	captured := append([]string(nil), queries...)
	mu.Unlock()

	parentReads := 0
	for _, q := range captured {
		if strings.Contains(q, parentTable) {
			parentReads++
		}
	}
	if parentReads != 1 {
		t.Fatalf("expected 1 batched parent label read for 2 rows, got %d\n--- queries ---\n%s",
			parentReads, strings.Join(captured, "\n"))
	}

	want := fmt.Sprint([]interface{}{parentID, "Root"})
	for _, record := range records {
		if got := fmt.Sprint(record["parent_id"]); got != want {
			t.Errorf("parent_id = %s, want %s", got, want)
		}
		if record["note"] != false {
			t.Errorf("null char note = %#v, want false", record["note"])
		}
	}
}

// A many2one target in another company is still labelled: the reference reads
// the target's display_name as superuser (fields.Many2one.convert_to_read uses
// value.sudo()), so the environment's company read scope must not filter the
// label lookup. This mirrors RPC-001: a company-A child whose parent lives in
// company B reads parent_id as [id, "B name"], not [id, ""].
func TestFormatRelationalFieldsLabelsCrossCompanyTarget(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	parentTable := uniqueWireTableName("wire_rpc1_parent")
	childTable := uniqueWireTableName("wire_rpc1_child")
	if _, err := pool.Exec(ctx, fmt.Sprintf(
		`CREATE TABLE %s (id serial PRIMARY KEY, name text, company_id integer)`, parentTable)); err != nil {
		t.Fatalf("create parent table: %v", err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(
		`CREATE TABLE %s (id serial PRIMARY KEY, name text, parent_id integer)`, childTable)); err != nil {
		t.Fatalf("create child table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, childTable))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, parentTable))
	})

	reg := registry.NewRegistry()
	parentModel := registry.NewModel("x.wire.rpc1parent", parentTable, "Parent", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, true, true, "res.company", "", "", "", nil),
	})
	childModel := registry.NewModel("x.wire.rpc1child", childTable, "Child", "", map[string]*registry.Field{
		"name":      registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent", false, false, true, "x.wire.rpc1parent", "", "", "", nil),
	})
	for _, model := range []*registry.Model{parentModel, childModel} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	const otherCompany, currentCompany int64 = 990001, 1
	var parentID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(
		`INSERT INTO %s (name, company_id) VALUES ($1, $2) RETURNING id`, parentTable), "CrossCo", otherCompany).Scan(&parentID); err != nil {
		t.Fatalf("insert cross-company parent: %v", err)
	}

	scopedCtx := env.WithEnv(ctx, env.New(ctx, pool, 1).WithOrganisation(currentCompany))
	// A plain scoped read cannot see the other company's parent, which is why
	// the label lookup must request the unscoped read.
	visible, err := operations.Read(scopedCtx, pool, reg, "x.wire.rpc1parent", parentTable, []int64{parentID}, []string{"name"})
	if err != nil {
		t.Fatalf("scoped read: %v", err)
	}
	if len(visible) != 0 {
		t.Fatalf("company-scoped read unexpectedly saw the other company's parent: %v", visible)
	}

	records := []map[string]interface{}{{"id": int64(1), "name": "Child", "parent_id": parentID}}
	if err := formatRelationalFields(scopedCtx, pool, reg, childModel, records); err != nil {
		t.Fatalf("formatRelationalFields: %v", err)
	}
	want := fmt.Sprint([]interface{}{parentID, "CrossCo"})
	if got := fmt.Sprint(records[0]["parent_id"]); got != want {
		t.Errorf("cross-company parent_id = %s, want %s", got, want)
	}
}

// TestNormalizeEmptyWriteValuesClearsReferenceTypes pins the field-type
// allowlist: a False (or nil) write clears char/text/html/selection/date/
// datetime/many2one to SQL NULL, coerces a False write on integer/float/monetary
// to zero (the reference reads it back as 0), and leaves a boolean's stored
// False and a non-clearable type untouched.
func TestNormalizeEmptyWriteValuesClearsReferenceTypes(t *testing.T) {
	reg := registry.NewRegistry()
	model := registry.NewModel("x.wire.clear", "x_wire_clear", "Wire Clear", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"notes":      registry.NewField("notes", "text", "Notes", false, false, true, "", "", "", "", nil),
		"body":       registry.NewField("body", "html", "Body", false, false, true, "", "", "", "", nil),
		"state":      registry.NewField("state", "selection", "State", false, false, true, "", "", "", "", nil),
		"start":      registry.NewField("start", "date", "Start", false, false, true, "", "", "", "", nil),
		"stamp":      registry.NewField("stamp", "datetime", "Stamp", false, false, true, "", "", "", "", nil),
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, true, "x.wire.clear", "", "", "", nil),
		"active":     registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"count":      registry.NewField("count", "integer", "Count", false, false, true, "", "", "", "", nil),
		"qty":        registry.NewField("qty", "integer", "Qty", false, false, true, "", "", "", "", nil),
		"rate":       registry.NewField("rate", "float", "Rate", false, false, true, "", "", "", "", nil),
		"amount":     registry.NewField("amount", "monetary", "Amount", false, false, true, "", "", "", "", nil),
	})
	if err := reg.Register(model); err != nil {
		t.Fatalf("register x.wire.clear: %v", err)
	}
	def, ok := reg.Get("x.wire.clear")
	if !ok {
		t.Fatal("x.wire.clear missing from the registry")
	}

	values := map[string]interface{}{
		"name":       false,
		"notes":      nil,
		"body":       false,
		"state":      false,
		"start":      false,
		"stamp":      false,
		"partner_id": false,
		"active":     false,
		"count":      0,
		"qty":        false,
		"rate":       false,
		"amount":     false,
		"unknown":    false,
	}
	normalizeEmptyWriteValues(def, values)

	for _, name := range []string{"name", "notes", "body", "state", "start", "stamp", "partner_id"} {
		if values[name] != nil {
			t.Errorf("%s = %#v, want nil (SQL NULL)", name, values[name])
		}
	}
	if got, ok := values["active"].(bool); !ok || got {
		t.Errorf("active = %#v, want false (a boolean keeps its stored value)", values["active"])
	}
	if values["count"] != 0 {
		t.Errorf("count = %#v, want 0 (an integer value is untouched)", values["count"])
	}
	// Odoo converts False to 0 for a numeric field rather than clearing it.
	if values["qty"] != int64(0) {
		t.Errorf("qty = %#v, want int64(0) (False coerces to 0 on an integer)", values["qty"])
	}
	if values["rate"] != float64(0) {
		t.Errorf("rate = %#v, want float64(0) (False coerces to 0 on a float)", values["rate"])
	}
	if values["amount"] != float64(0) {
		t.Errorf("amount = %#v, want float64(0) (False coerces to 0 on a monetary)", values["amount"])
	}
	if got, ok := values["unknown"].(bool); !ok || got {
		t.Errorf("unknown = %#v, want false (an unknown field is untouched)", values["unknown"])
	}

	set := map[string]interface{}{
		"name": "keep", "start": "2026-01-02", "partner_id": int64(5), "active": true,
		"count": 3, "qty": 7, "rate": 12.5, "amount": 99.99,
	}
	normalizeEmptyWriteValues(def, set)
	if set["name"] != "keep" || set["start"] != "2026-01-02" || set["partner_id"] != int64(5) || set["active"] != true {
		t.Errorf("set values were rewritten: %#v", set)
	}
	if set["count"] != 3 || set["qty"] != 7 || set["rate"] != 12.5 || set["amount"] != 99.99 {
		t.Errorf("set numeric values were rewritten: %#v", set)
	}
}
