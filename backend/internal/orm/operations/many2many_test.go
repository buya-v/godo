package operations

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestMany2manyStoreForRequiresDeclaration(t *testing.T) {
	declared := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "account.tax", "", "", "", nil).
		SetRelationTable("account_tax_rel", "account_id", "tag_id")
	store, err := many2manyStoreFor("res_partner", "account_tax", declared)
	if err != nil {
		t.Fatalf("declared junction should be usable: %v", err)
	}
	j, ok := store.(declaredJunction)
	if !ok || j.table != "account_tax_rel" || j.own != "account_id" || j.other != "tag_id" {
		t.Fatalf("unexpected store for declared junction: %#v", store)
	}

	undeclared := registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "account.tax", "", "", "", nil)
	if _, err := many2manyStoreFor("res_partner", "account_tax", undeclared); err == nil {
		t.Fatal("undeclared many2many should be a registration error")
	}

	// An array-stored many2many (ir.ui.menu.groups_id) resolves to the array
	// column store, not a junction.
	arrayStored := registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetArrayStored()
	store, err = many2manyStoreFor("ir_ui_menu", "res_groups", arrayStored)
	if err != nil {
		t.Fatalf("array-stored many2many should be usable: %v", err)
	}
	a, ok := store.(arrayStoredMany2many)
	if !ok || a.table != "ir_ui_menu" || a.column != "groups_id" || a.relatedTable != "res_groups" {
		t.Fatalf("unexpected store for array-stored many2many: %#v", store)
	}
	if _, err := many2manyStoreFor("", "", arrayStored); err == nil {
		t.Fatal("array-stored many2many without model/relation tables should be an error")
	}
}

func TestParseMany2manyCommands(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		wantOk  bool
		wantLen int
	}{
		{
			name: "replace all command",
			input: []interface{}{
				[]interface{}{6, 0, []interface{}{1, 2, 3}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "add command",
			input: []interface{}{
				[]interface{}{4, 5},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "remove command",
			input: []interface{}{
				[]interface{}{5, 3},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "multiple commands",
			input: []interface{}{
				[]interface{}{4, 1},
				[]interface{}{4, 2},
				[]interface{}{5, 3},
			},
			wantOk:  true,
			wantLen: 3,
		},
		{
			name:    "invalid - not array",
			input:   "invalid",
			wantOk:  false,
			wantLen: 0,
		},
		{
			name: "invalid - contains non-array",
			input: []interface{}{
				"not an array",
			},
			wantOk:  false,
			wantLen: 0,
		},
		{
			name:    "empty array",
			input:   []interface{}{},
			wantOk:  true,
			wantLen: 0,
		},
		{
			name:    "nil input",
			input:   nil,
			wantOk:  false,
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commands, ok := parseMany2manyCommands(tt.input)
			if ok != tt.wantOk {
				t.Errorf("parseMany2manyCommands() ok = %v, want %v", ok, tt.wantOk)
			}
			if ok && len(commands) != tt.wantLen {
				t.Errorf("parseMany2manyCommands() len = %d, want %d", len(commands), tt.wantLen)
			}
		})
	}
}

func TestParseMany2manyCommandsContent(t *testing.T) {
	// Test the actual content of parsed commands
	input := []interface{}{
		[]interface{}{6, 0, []interface{}{10, 20, 30}},
		[]interface{}{4, 5},
	}

	commands, ok := parseMany2manyCommands(input)
	if !ok {
		t.Fatal("Expected parseMany2manyCommands to succeed")
	}

	if len(commands) != 2 {
		t.Fatalf("Expected 2 commands, got %d", len(commands))
	}

	// Check first command (replace)
	cmd1 := commands[0]
	if len(cmd1) != 3 {
		t.Errorf("First command should have 3 elements, got %d", len(cmd1))
	}
	if cmd1[0].(int) != 6 {
		t.Errorf("First command type should be 6, got %v", cmd1[0])
	}

	// Check second command (add)
	cmd2 := commands[1]
	if len(cmd2) != 2 {
		t.Errorf("Second command should have 2 elements, got %d", len(cmd2))
	}
	if cmd2[0].(int) != 4 {
		t.Errorf("Second command type should be 4, got %v", cmd2[0])
	}
	if cmd2[1].(int) != 5 {
		t.Errorf("Second command ID should be 5, got %v", cmd2[1])
	}
}

func TestHandleMany2manyFieldsNilRegistry(t *testing.T) {
	values := map[string]interface{}{
		"name":      "test",
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{1, 2}}},
	}

	// With nil registry, should return values unchanged
	result, err := HandleMany2manyFields(nil, nil, nil, "res.users", 1, values)
	if err != nil {
		t.Errorf("HandleMany2manyFields with nil registry should not error: %v", err)
	}

	if result == nil {
		t.Error("Result should not be nil")
	}

	// Values should be returned as-is
	if result["name"] != "test" {
		t.Errorf("Expected name 'test', got %v", result["name"])
	}
}

func TestParseMany2manyCommandsTypes(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		wantOk  bool
		wantLen int
	}{
		{
			name: "replace with float64 IDs",
			input: []interface{}{
				[]interface{}{6, 0, []interface{}{float64(1), float64(2), float64(3)}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "replace with int64 IDs",
			input: []interface{}{
				[]interface{}{6, 0, []interface{}{int64(1), int64(2)}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "add with float64 ID",
			input: []interface{}{
				[]interface{}{4, float64(5)},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "remove with int64 ID",
			input: []interface{}{
				[]interface{}{5, int64(3)},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "clear all",
			input: []interface{}{
				[]interface{}{6, 0, []interface{}{}},
			},
			wantOk:  true,
			wantLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commands, ok := parseMany2manyCommands(tt.input)
			if ok != tt.wantOk {
				t.Errorf("parseMany2manyCommands() ok = %v, want %v", ok, tt.wantOk)
			}
			if ok && len(commands) != tt.wantLen {
				t.Errorf("parseMany2manyCommands() len = %d, want %d", len(commands), tt.wantLen)
			}
		})
	}
}

func TestParseMany2manyCommandsClearAll(t *testing.T) {
	// Test clear all command [[6, 0, []]]
	input := []interface{}{
		[]interface{}{6, 0, []interface{}{}},
	}

	commands, ok := parseMany2manyCommands(input)
	if !ok {
		t.Fatal("Expected parseMany2manyCommands to succeed")
	}

	if len(commands) != 1 {
		t.Fatalf("Expected 1 command, got %d", len(commands))
	}

	cmd := commands[0]
	if cmd[0].(int) != 6 {
		t.Errorf("Expected command type 6, got %v", cmd[0])
	}

	idsArray := cmd[2].([]interface{})
	if len(idsArray) != 0 {
		t.Errorf("Expected empty IDs array for clear, got %d elements", len(idsArray))
	}
}

func TestHandleMany2manyFieldsModelNotFound(t *testing.T) {
	reg := newTestRegistry()

	values := map[string]interface{}{
		"name":      "test",
		"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{1, 2}}},
	}

	// With model not in registry, should return values unchanged
	result, err := HandleMany2manyFields(nil, nil, reg, "nonexistent.model", 1, values)
	if err != nil {
		t.Errorf("HandleMany2manyFields with model not found should not error: %v", err)
	}

	if result == nil {
		t.Error("Result should not be nil")
	}
}

func TestHandleMany2manyFieldsSeparatesFields(t *testing.T) {
	reg := newTestRegistryWithM2M()

	// Test with values that DON'T contain many2many fields
	// This tests the field separation logic without needing database
	values := map[string]interface{}{
		"name":  "test user",
		"email": "test@example.com",
	}

	result, err := HandleMany2manyFields(nil, nil, reg, "res.users", 1, values)
	if err != nil {
		t.Errorf("HandleMany2manyFields should not error for non-m2m fields: %v", err)
	}

	if result["name"] != "test user" {
		t.Errorf("Expected name 'test user', got %v", result["name"])
	}
	if result["email"] != "test@example.com" {
		t.Errorf("Expected email 'test@example.com', got %v", result["email"])
	}
}

// Helper to create a test registry
func newTestRegistry() *registry.Registry {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)
	return reg
}

// Helper to create a test registry with many2many field
func newTestRegistryWithM2M() *registry.Registry {
	reg := registry.NewRegistry()

	// Register res.users with groups_id many2many
	userFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"email":     registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	userModel := registry.NewModel("res.users", "res_users", "Users", "base", userFields)
	reg.Register(userModel)

	// Register res.groups
	groupFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	groupModel := registry.NewModel("res.groups", "res_groups", "Groups", "base", groupFields)
	reg.Register(groupModel)

	return reg
}

func TestProcessMany2manyFieldNoRelation(t *testing.T) {
	reg := registry.NewRegistry()

	// Create a field with no relation set
	fields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"tag_ids": registry.NewField("tag_ids", "many2many", "Tags", false, false, false, "", "", "", "", nil), // No relation
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	field := fields["tag_ids"]
	value := []interface{}{[]interface{}{6, 0, []interface{}{1, 2}}}

	err := processMany2manyField(nil, nil, reg, "test.model", "test_model", "tag_ids", field, 1, value)
	if err == nil {
		t.Error("Expected error for field with no relation")
	}
}

func TestParseMany2manyCommandsFlatIDs(t *testing.T) {
	commands, ok := parseMany2manyCommands([]interface{}{float64(1), float64(2)})
	if !ok || len(commands) != 1 || commands[0][0] != 6 {
		t.Fatalf("expected flat IDs to normalize to replace command, got %#v (ok=%v)", commands, ok)
	}
	if ids, ok := commands[0][2].([]interface{}); !ok || len(ids) != 2 || ids[0] != int64(1) {
		t.Fatalf("expected normalized int64 IDs, got %#v", commands[0][2])
	}
}

func TestParseMany2manyCommandsEmptyAndInvalid(t *testing.T) {
	commands, ok := parseMany2manyCommands([]interface{}{})
	if !ok || len(commands) != 0 {
		t.Fatalf("expected empty IDs to normalize to no-op, got %#v (ok=%v)", commands, ok)
	}
	if _, ok := parseMany2manyCommands([]interface{}{float64(0)}); ok {
		t.Fatal("expected zero relation ID to be rejected")
	}
}
