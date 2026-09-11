package jsonrpc

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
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
	if normalizeColumnDefault("true") != true {
		t.Fatal("expected boolean true")
	}
	if normalizeColumnDefault("0") != int64(0) {
		t.Fatal("expected numeric zero")
	}
	if normalizeColumnDefault("CURRENT_TIMESTAMP") != "CURRENT_TIMESTAMP" {
		t.Fatal("expected expression to remain visible")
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
