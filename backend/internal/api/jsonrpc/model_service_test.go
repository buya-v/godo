package jsonrpc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestParseModelCallDirect(t *testing.T) {
	call, err := parseModelCall(json.RawMessage(`{
		"model":"res.partner",
		"method":"search_read",
		"args":[[["active","=",true]]],
		"kwargs":{"fields":["name"],"limit":5}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Model != "res.partner" || call.Method != "search_read" || len(call.Args) != 1 {
		t.Fatalf("unexpected call: %#v", call)
	}
	if intKeyword(call.Kwargs, "limit") != 5 {
		t.Fatalf("unexpected kwargs: %#v", call.Kwargs)
	}
}

func TestFieldsGetReturnsStandardMetadata(t *testing.T) {
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.test", "x_test", "", "", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(nil, nil, reg, nil, nil, modelCall{Model: "x.test", Method: "fields_get", Args: []interface{}{[]interface{}{"name"}}})
	if err != nil {
		t.Fatal(err)
	}
	fields := result.(map[string]interface{})
	meta := fields["name"].(map[string]interface{})
	if meta["type"] != "char" || meta["string"] != "Name" || meta["required"] != true {
		t.Fatalf("unexpected metadata: %#v", meta)
	}
}

func TestOnchangeReturnsOdooEnvelope(t *testing.T) {
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.test", "x_test", "", "", nil)); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(nil, nil, reg, nil, nil, modelCall{
		Model: "x.test", Method: "onchange",
		Args: []interface{}{[]interface{}{}, map[string]interface{}{"name": "Acme"}, []interface{}{"name"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	envelope := result.(map[string]interface{})
	// The pinned Odoo 18 reference returns only "value" when no warning was
	// raised, and never carries Odoo 16's removed "domain" key.
	if _, present := envelope["domain"]; present {
		t.Fatalf("onchange must not carry a domain key in Odoo 18: %#v", envelope)
	}
	if _, present := envelope["warning"]; present {
		t.Fatalf("onchange must omit an empty warning: %#v", envelope)
	}
	if envelope["value"].(map[string]interface{})["name"] != "Acme" {
		t.Fatalf("values were not preserved: %#v", envelope)
	}
}

func TestOnchangeInvokesModelHook(t *testing.T) {
	reg := registry.NewRegistry()
	model := registry.NewModel("x.hooked", "x_hooked", "", "", nil).SetOnchange(
		func(_ context.Context, values map[string]interface{}, changed []string, _ map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error) {
			values["display_name"] = values["name"].(string) + "!"
			return values, map[string]interface{}{"country_id": []interface{}{}}, map[string]interface{}{"title": "Updated"}, nil
		},
	)
	if err := reg.Register(model); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.hooked", Method: "onchange",
		Args: []interface{}{[]interface{}{}, map[string]interface{}{"name": "Acme"}, []interface{}{"name"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	envelope := result.(map[string]interface{})
	if envelope["value"].(map[string]interface{})["display_name"] != "Acme!" {
		t.Fatalf("hook did not update values: %#v", envelope)
	}
	if envelope["warning"] == nil {
		t.Fatalf("hook warning was not preserved: %#v", envelope)
	}
	if _, present := envelope["domain"]; present {
		t.Fatalf("Odoo 18 onchange drops the handler's domain: %#v", envelope)
	}
}

func TestNormalizeColumnDefault(t *testing.T) {
	// The reference's default_get answers a value, never the SQL expression:
	// sale.order.date_order's default arrives as the current time in the
	// datetime wire form.
	now := time.Date(2026, 9, 11, 10, 55, 35, 0, time.FixedZone("UTC+8", 8*3600))
	tests := []struct {
		raw  string
		want interface{}
	}{
		{"true", true},
		{"0", int64(0)},
		{"0.01", 0.01},
		{"CURRENT_TIMESTAMP", "2026-09-11 02:55:35"},
		{"now()", "2026-09-11 02:55:35"},
		{"CURRENT_DATE", "2026-09-11"},
		{"'draft'::character varying", "draft"},
		{"'tree,form'::character varying", "tree,form"},
		{"'it''s'::text", "it's"},
		{"'-1'::integer", int64(-1)},
		{"'0'::character varying", "0"},
	}
	for _, tt := range tests {
		if got := normalizeColumnDefault(tt.raw, now); got != tt.want {
			t.Errorf("normalizeColumnDefault(%q) = %#v, want %#v", tt.raw, got, tt.want)
		}
	}
}

func TestParseModelCallJWTExecuteKW(t *testing.T) {
	call, err := parseModelCall(json.RawMessage(`{
		"service":"object",
		"method":"execute_kw",
		"args":["res.partner","read",[[1,2]],{"fields":["name"]}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Model != "res.partner" || call.Method != "read" {
		t.Fatalf("unexpected call: %#v", call)
	}
	ids, err := idsArgument(call.Args, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("unexpected ids: %#v", ids)
	}
}

func TestParseModelCallOdooShape(t *testing.T) {
	call, err := parseModelCall(json.RawMessage(`{
		"service":"object",
		"method":"execute_kw",
		"args":["database",7,"ignored-password","res.partner","search_count",[[]],{}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Model != "res.partner" || call.Method != "search_count" {
		t.Fatalf("unexpected call: %#v", call)
	}
}

func TestParseModelCallRejectsUnsupportedService(t *testing.T) {
	_, err := parseModelCall(json.RawMessage(`{"service":"common","method":"version","args":[]}`))
	if err == nil {
		t.Fatal("expected unsupported service error")
	}
}

func TestToIDsRejectsNonNumericValues(t *testing.T) {
	if _, err := toIDs([]interface{}{"one"}); err == nil {
		t.Fatal("expected ID validation error")
	}
}

func TestRecordNameFieldPrefersNameThenXName(t *testing.T) {
	named := registry.NewModel("x.named", "x_named", "", "", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	})
	if got := recordNameField(named); got != "name" {
		t.Fatalf("recordNameField(name model) = %q, want name", got)
	}

	custom := registry.NewModel("x.custom", "x_custom", "", "", map[string]*registry.Field{
		"x_name": registry.NewField("x_name", "char", "Name", true, false, true, "", "", "", "", nil),
	})
	if got := recordNameField(custom); got != "x_name" {
		t.Fatalf("recordNameField(x_name model) = %q, want x_name", got)
	}

	nameless := registry.NewModel("x.nameless", "x_nameless", "", "", map[string]*registry.Field{
		"code": registry.NewField("code", "char", "Code", false, false, true, "", "", "", "", nil),
	})
	if got := recordNameField(nameless); got != "" {
		t.Fatalf("recordNameField(nameless model) = %q, want empty", got)
	}
}

func TestNameCreateWithoutRecNameReturnsFalse(t *testing.T) {
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.nameless", "x_nameless", "", "", map[string]*registry.Field{
		"code": registry.NewField("code", "char", "Code", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	result, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.nameless", Method: "name_create", Args: []interface{}{"Anything"},
	})
	if err != nil {
		t.Fatalf("name_create on a nameless model must not raise: %v", err)
	}
	if result != false {
		t.Fatalf("name_create on a nameless model = %#v, want false", result)
	}
}

func TestNameCreateRejectsInvalidArguments(t *testing.T) {
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.named", "x_named", "", "", map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}

	if _, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.named", Method: "name_create", Args: []interface{}{},
	}); err == nil {
		t.Fatal("name_create without a name must fail")
	}
	if _, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.named", Method: "name_create", Args: []interface{}{42},
	}); err == nil {
		t.Fatal("name_create with a non-string name must fail")
	}
}

func TestNameCreateIntegration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.NewRegistry()
	testutil.RegisterTestModels(t, reg)

	name := testutil.UniqueName("NameCreate")
	result, err := executeModelCall(ctx, pool, reg, nil, nil, modelCall{
		Model: "res.partner", Method: "name_create", Args: []interface{}{name},
	})
	if err != nil {
		t.Fatalf("name_create failed: %v", err)
	}
	pair, ok := result.([]interface{})
	if !ok || len(pair) != 2 {
		t.Fatalf("name_create returned %#v, want [id, display_name]", result)
	}
	id, ok := pair[0].(int64)
	if !ok || id <= 0 {
		t.Fatalf("name_create id = %#v, want a positive int64", pair[0])
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM res_partner WHERE id = $1", id); err != nil {
			t.Logf("cleanup of name_create row %d failed: %v", id, err)
		}
	})
	if pair[1] != name {
		t.Fatalf("name_create display name = %#v, want %q", pair[1], name)
	}

	var stored string
	if err := pool.QueryRow(ctx, "SELECT name FROM res_partner WHERE id = $1", id).Scan(&stored); err != nil {
		t.Fatalf("read created partner: %v", err)
	}
	if stored != name {
		t.Fatalf("stored name = %q, want %q", stored, name)
	}
}

func TestOnchangeFirstCallFillsFieldsSpecDefaults(t *testing.T) {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"count":      registry.NewField("count", "integer", "Count", false, false, false, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"line_ids":   registry.NewField("line_ids", "one2many", "Lines", false, false, false, "x.line", "x_test_id", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("x.test", "x_test", "Test", "", fields)); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.test", Method: "onchange",
		Args: []interface{}{
			[]interface{}{},
			map[string]interface{}{},
			[]interface{}{},
			map[string]interface{}{
				"name":       map[string]interface{}{},
				"count":      map[string]interface{}{},
				"company_id": map[string]interface{}{},
				"line_ids":   map[string]interface{}{},
			},
		},
	})
	if err != nil {
		t.Fatalf("onchange first_call failed: %v", err)
	}
	value := result.(map[string]interface{})["value"].(map[string]interface{})
	for field, want := range map[string]interface{}{"name": false, "count": 0, "company_id": false} {
		got, present := value[field]
		if !present || got != want {
			t.Errorf("first_call %s = %#v (present=%v), want %#v", field, got, present, want)
		}
	}
	if list, ok := value["line_ids"].([]interface{}); !ok || len(list) != 0 {
		t.Errorf("first_call line_ids = %#v, want []", value["line_ids"])
	}
}

// A model's default hook answers a first_call field the schema cannot, the way
// res.users.company_id falls back to env.company. The hook is model-scoped, so
// a model without one still answers the empty form.
func TestOnchangeFirstCallUsesModelDefaultsHook(t *testing.T) {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("x.zq7defaults", "x_zq7_defaults", "Defaults", "", fields)); err != nil {
		t.Fatal(err)
	}
	operations.RegisterModelDefaults("x.zq7defaults", func(_ context.Context, _ *db.Pool, requested []string) map[string]interface{} {
		for _, name := range requested {
			if name == "company_id" {
				return map[string]interface{}{"company_id": int64(9)}
			}
		}
		return nil
	})

	result, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.zq7defaults", Method: "onchange",
		Args: []interface{}{
			[]interface{}{},
			map[string]interface{}{},
			[]interface{}{},
			map[string]interface{}{"company_id": map[string]interface{}{}},
		},
	})
	if err != nil {
		t.Fatalf("onchange first_call failed: %v", err)
	}
	value := result.(map[string]interface{})["value"].(map[string]interface{})
	if got := value["company_id"]; got != int64(9) {
		t.Errorf("first_call company_id = %#v, want the model default 9", got)
	}
}

// A fields_spec field the model does not register still gets the reference's
// empty form (False) rather than being omitted: res.partner.country_id is not
// modelled by godo, but onchange([], {}, [], {"country_id": {}}) answers
// country_id: False in the reference.
func TestOnchangeFirstCallAnswersUnmodeledSpecFieldAsFalse(t *testing.T) {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"name": registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("x.zq7unmodeled", "x_zq7_unmodeled", "Unmodeled", "", fields)); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(context.Background(), nil, reg, nil, nil, modelCall{
		Model: "x.zq7unmodeled", Method: "onchange",
		Args: []interface{}{
			[]interface{}{},
			map[string]interface{}{},
			[]interface{}{},
			map[string]interface{}{"name": map[string]interface{}{}, "country_id": map[string]interface{}{}},
		},
	})
	if err != nil {
		t.Fatalf("onchange first_call failed: %v", err)
	}
	value := result.(map[string]interface{})["value"].(map[string]interface{})
	if got, present := value["country_id"]; !present || got != false {
		t.Errorf("first_call country_id = %#v (present=%v), want False", got, present)
	}
}

// A plain {} many2one spec must stay a bare id: turning it into an [id, name]
// pair is the read-side shape, not onchange's. An unset field answers False/0,
// never JSON null.
func TestFormatOnchangeValuesKeepsPlainMany2oneBare(t *testing.T) {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"count":      registry.NewField("count", "integer", "Count", false, false, false, "", "", "", "", nil),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("x.test", "x_test", "Test", "", fields)); err != nil {
		t.Fatal(err)
	}
	model, _ := reg.Get("x.test")
	values := map[string]interface{}{"company_id": int64(7), "name": nil, "count": nil}
	formatOnchangeValues(context.Background(), nil, reg, model, values, map[string]interface{}{
		"company_id": map[string]interface{}{},
		"name":       map[string]interface{}{},
		"count":      map[string]interface{}{},
	})
	if values["company_id"] != int64(7) {
		t.Errorf("plain {} spec turned company_id into %#v, want the bare id 7", values["company_id"])
	}
	if values["name"] != false {
		t.Errorf("unset char rendered as %#v, want False", values["name"])
	}
	if values["count"] != 0 {
		t.Errorf("unset integer rendered as %#v, want 0", values["count"])
	}
}

// A fields_spec entry with a "fields" sub-spec answers the many2one as an
// object carrying the requested subfields, matched against the pinned
// reference's {id, display_name} answer.
func TestOnchangeMany2oneSubfieldsObjectIntegration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.NewRegistry()
	testutil.RegisterTestModels(t, reg)
	fields := map[string]*registry.Field{
		"partner_id": registry.NewField("partner_id", "many2one", "Partner", false, false, false, "res.partner", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("x.test", "x_test", "Test", "", fields)); err != nil {
		t.Fatal(err)
	}
	model, _ := reg.Get("x.test")

	name := testutil.UniqueName("OnchangeSub")
	created, err := executeModelCall(ctx, pool, reg, nil, nil, modelCall{
		Model: "res.partner", Method: "name_create", Args: []interface{}{name},
	})
	if err != nil {
		t.Fatalf("name_create failed: %v", err)
	}
	pair := created.([]interface{})
	id := pair[0].(int64)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM res_partner WHERE id = $1", id); err != nil {
			t.Logf("cleanup of onchange subfield row %d failed: %v", id, err)
		}
	})

	values := map[string]interface{}{"partner_id": id}
	formatOnchangeValues(ctx, pool, reg, model, values, map[string]interface{}{
		"partner_id": map[string]interface{}{
			"fields": map[string]interface{}{"display_name": map[string]interface{}{}},
		},
	})
	object, ok := values["partner_id"].(map[string]interface{})
	if !ok {
		t.Fatalf("subfield spec answered %#v, want an object", values["partner_id"])
	}
	if object["id"] != id {
		t.Errorf("object id = %#v, want %d", object["id"], id)
	}
	if object["display_name"] != name {
		t.Errorf("object display_name = %#v, want %q", object["display_name"], name)
	}
}

func TestApplyCallContext(t *testing.T) {
	base := env.New(context.Background(), nil, 106).WithOrganisation(7)

	// A call with no context leaves the environment untouched.
	if got := applyCallContext(base, map[string]interface{}{}); got != base {
		t.Fatal("expected the same environment when no context is supplied")
	}

	// The reference's context keys reach the ORM: active_test suspends the
	// archive filter, and lang/tz update the environment's dedicated fields as
	// well as the context map.
	merged := applyCallContext(base, map[string]interface{}{"context": map[string]interface{}{
		"active_test": false,
		"lang":        "am_ET",
		"tz":          "Africa/Addis_Ababa",
		"custom":      "kept",
	}})
	if value, ok := merged.GetContext("active_test"); !ok || value != false {
		t.Errorf("active_test = %#v (present=%v), want false", value, ok)
	}
	if merged.Lang() != "am_ET" {
		t.Errorf("Lang() = %q, want am_ET", merged.Lang())
	}
	if merged.Tz() != "Africa/Addis_Ababa" {
		t.Errorf("Tz() = %q, want Africa/Addis_Ababa", merged.Tz())
	}
	if value, ok := merged.GetContext("custom"); !ok || value != "kept" {
		t.Errorf("custom context entry = %#v (present=%v), want kept", value, ok)
	}
	if _, ok := base.GetContext("active_test"); ok {
		t.Error("applyCallContext mutated the source environment")
	}

	// Client-supplied identity keys must not override the authenticated
	// request's identity.
	spoofed := applyCallContext(base, map[string]interface{}{"context": map[string]interface{}{
		"uid": int64(1), "user_id": int64(1), "su": true, "company_id": int64(999),
	}})
	if spoofed.UID() != 106 {
		t.Errorf("UID() = %d, want the authenticated 106", spoofed.UID())
	}
	if spoofed.Organisation() != 7 {
		t.Errorf("Company() = %d, want 7", spoofed.Organisation())
	}
	if spoofed.IsSuperuser() {
		t.Error("client context granted superuser mode")
	}
}

func fieldsGetRawEntries(t *testing.T) map[string]map[string]json.RawMessage {
	t.Helper()
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"name":    registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"plain":   registry.NewField("plain", "char", "Plain", false, false, true, "", "", "", "", nil),
		"partner": registry.NewField("partner", "many2one", "Partner", false, false, true, "res.partner", "", "", "", nil),
		"tags":    registry.NewField("tags", "many2many", "Tags", false, false, true, "x.tag", "", "", "", nil),
		"total":   registry.NewField("total", "float", "Total", false, true, false, "", "", "", "_compute_total", []string{"price", "qty"}),
	}
	if err := reg.Register(registry.NewModel("x.test", "x_test", "", "", fields)); err != nil {
		t.Fatal(err)
	}
	result, err := executeModelCall(nil, nil, reg, nil, nil, modelCall{Model: "x.test", Method: "fields_get", Args: []interface{}{[]interface{}{}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFieldsGetCharFieldCarriesDependsTranslateAndCompanyDependent(t *testing.T) {
	entries := fieldsGetRawEntries(t)
	for _, key := range []string{"depends", "translate", "company_dependent"} {
		if _, ok := entries["name"][key]; !ok {
			t.Errorf("char field missing %q: %v", key, entries["name"])
		}
	}
	if string(entries["name"]["translate"]) != "true" {
		t.Errorf("translatable char translate = %s, want true", entries["name"]["translate"])
	}
	if string(entries["plain"]["translate"]) != "false" {
		t.Errorf("non-translatable char translate = %s, want false", entries["plain"]["translate"])
	}
	if string(entries["name"]["company_dependent"]) != "false" {
		t.Errorf("company_dependent = %s, want false", entries["name"]["company_dependent"])
	}
}

func TestFieldsGetOmitsTranslateOnMany2oneAndMany2many(t *testing.T) {
	entries := fieldsGetRawEntries(t)
	for _, name := range []string{"partner", "tags", "total"} {
		if _, ok := entries[name]["translate"]; ok {
			t.Errorf("%s must not carry translate", name)
		}
		// depends and company_dependent stay unconditional.
		for _, key := range []string{"depends", "company_dependent"} {
			if _, ok := entries[name][key]; !ok {
				t.Errorf("%s missing %q", name, key)
			}
		}
	}
}

func TestFieldsGetDependsIsEmptyArrayNotNull(t *testing.T) {
	entries := fieldsGetRawEntries(t)
	for _, name := range []string{"name", "partner", "tags"} {
		if got := string(entries[name]["depends"]); got != "[]" {
			t.Errorf("%s depends raw JSON = %s, want []", name, got)
		}
	}
}

func TestFieldsGetReportsDeclaredDepends(t *testing.T) {
	entries := fieldsGetRawEntries(t)
	if got := string(entries["total"]["depends"]); got != `["price","qty"]` {
		t.Errorf("total depends raw JSON = %s, want [\"price\",\"qty\"]", got)
	}
}
