package jsonrpc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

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
