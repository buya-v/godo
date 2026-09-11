package jsonrpc

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// Odoo's onchange(ids, values, field_names, fields_spec) only returns a change
// for a field named in fields_spec. The reference answers {} when the field a
// hook changes (res.users login -> email) is outside the spec, which is what
// these cases pin.

func TestOnchangeFieldsSpec(t *testing.T) {
	spec := map[string]interface{}{"login": map[string]interface{}{}, "email": map[string]interface{}{}}

	cases := []struct {
		name string
		args []interface{}
		want map[string]interface{}
	}{
		{name: "absent", args: []interface{}{[]interface{}{}, map[string]interface{}{}, []interface{}{"login"}}},
		{name: "present-as-fourth-arg", args: []interface{}{[]interface{}{}, map[string]interface{}{}, []interface{}{"login"}, spec}, want: spec},
		{name: "non-map-is-ignored", args: []interface{}{[]interface{}{}, map[string]interface{}{}, []interface{}{"login"}, "nope"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := onchangeFieldsSpec(tc.args)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("onchangeFieldsSpec() = %v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("onchangeFieldsSpec() = nil, want %v", tc.want)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("onchangeFieldsSpec() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFilterOnchangeFields(t *testing.T) {
	fields := map[string]*registry.Field{
		"login": registry.NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
	}
	model := registry.NewModel("res.users", "res_users", "Users", "", fields)

	cases := []struct {
		name   string
		values map[string]interface{}
		spec   map[string]interface{}
		want   map[string]interface{}
	}{
		{
			name:   "requested field is kept",
			values: map[string]interface{}{"email": "a@example.com"},
			spec:   map[string]interface{}{"email": map[string]interface{}{}},
			want:   map[string]interface{}{"email": "a@example.com"},
		},
		{
			name:   "unrequested field is dropped",
			values: map[string]interface{}{"email": "a@example.com"},
			spec:   map[string]interface{}{"login": map[string]interface{}{}},
			want:   map[string]interface{}{},
		},
		{
			name:   "non-model keys are preserved",
			values: map[string]interface{}{"email": "a@example.com", "warning": "kept"},
			spec:   map[string]interface{}{},
			want:   map[string]interface{}{"warning": "kept"},
		},
		{
			name:   "nil values stay nil",
			values: nil,
			spec:   map[string]interface{}{},
			want:   nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := filterOnchangeFields(model, tc.values, tc.spec)
			if len(got) != len(tc.want) {
				t.Fatalf("filterOnchangeFields() = %v, want %v", got, tc.want)
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("filterOnchangeFields()[%q] = %v, want %v", key, got[key], want)
				}
			}
		})
	}
}
