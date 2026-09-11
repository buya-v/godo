package jsonrpc

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// Odoo's contract is copy(id) with a bare integer -- execute_kw(..., "copy",
// [42]) -- and JSON numbers decode as float64. godo required a list and
// rejected the reference's own call shape with "record IDs must be an array".
func TestSingleIDArgument(t *testing.T) {
	tests := []struct {
		name    string
		args    []interface{}
		want    int64
		wantErr bool
	}{
		{"bare float64 as JSON decodes it", []interface{}{float64(42)}, 42, false},
		{"bare int64", []interface{}{int64(42)}, 42, false},
		{"bare int", []interface{}{42}, 42, false},
		{"single-element list still accepted", []interface{}{[]interface{}{float64(42)}}, 42, false},
		{"no argument", []interface{}{}, 0, true},
		{"two ids are ambiguous", []interface{}{[]interface{}{float64(1), float64(2)}}, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := singleIDArgument(tt.args, 0)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("singleIDArgument(%#v) = %d, want an error", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("singleIDArgument(%#v) returned error: %v", tt.args, err)
			}
			if got != tt.want {
				t.Errorf("singleIDArgument(%#v) = %d, want %d", tt.args, got, tt.want)
			}
		})
	}
}

// The reference marks res.users.password copy=False, so copy must not carry
// the source's credential into the new record even though the column exists.
func TestCopyableValuesHonoursCopyOption(t *testing.T) {
	fields := map[string]*registry.Field{
		"name":         registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login":        registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"password":     registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil).SetCopy(false),
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "compute", nil),
		"line_ids":     registry.NewField("line_ids", "one2many", "Lines", false, false, false, "res.partner", "", "", "", nil),
	}
	if fields["name"].Copy() != true || fields["password"].Copy() != false {
		t.Fatalf("field copy defaults changed: name=%v password=%v", fields["name"].Copy(), fields["password"].Copy())
	}
	model := registry.NewModel("test.copy", "test_copy", "Copy Probe", "", fields)

	values := copyableValues(model, map[string]interface{}{
		"id":            7,
		"create_date":   "2024-01-01 00:00:00",
		"name":          "Source",
		"login":         "source@example.com",
		"password":      "hashed-secret",
		"display_name":  "Source",
		"line_ids":      []interface{}{1, 2},
		"unknown_field": "ignored",
	})

	if _, ok := values["password"]; ok {
		t.Errorf("copyableValues kept copy=False field password: %#v", values["password"])
	}
	if got := values["login"]; got != "source@example.com" {
		t.Errorf("copyableValues login = %v, want the source value", got)
	}
	if _, ok := values["name"]; !ok {
		t.Errorf("copyableValues dropped name, a plain copied field")
	}
	for _, excluded := range []string{"id", "create_date", "display_name", "line_ids", "unknown_field"} {
		if _, ok := values[excluded]; ok {
			t.Errorf("copyableValues kept %q, which is not a copyable stored column", excluded)
		}
	}
}
