package operations

import (
	"testing"
)

func TestGetJunctionTableName(t *testing.T) {
	tests := []struct {
		name       string
		model1     string
		model2     string
		fieldName  string
		expected   string
	}{
		{
			name:      "basic models",
			model1:    "res.users",
			model2:    "res.groups",
			fieldName: "groups_ids",
			expected:  "res_users_res_groups_groups_ids_rel",
		},
		{
			name:      "simple model names",
			model1:    "product.product",
			model2:    "product.category",
			fieldName: "category_ids",
			expected:  "product_product_product_category_category_ids_rel",
		},
		{
			name:      "single word models",
			model1:    "users",
			model2:    "groups",
			fieldName: "tags",
			expected:  "users_groups_tags_rel",
		},
		{
			name:      "complex field name",
			model1:    "sale.order",
			model2:    "account.tax",
			fieldName: "tax_line_ids",
			expected:  "sale_order_account_tax_tax_line_ids_rel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getJunctionTableName(tt.model1, tt.model2, tt.fieldName)
			if result != tt.expected {
				t.Errorf("getJunctionTableName(%q, %q, %q) = %q, want %q",
					tt.model1, tt.model2, tt.fieldName, result, tt.expected)
			}
		})
	}
}

func TestParseMany2manyCommands(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		wantOk   bool
		wantLen  int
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
		"name":       "test",
		"groups_ids": []interface{}{[]interface{}{6, 0, []interface{}{1, 2}}},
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
		name     string
		input    interface{}
		wantOk   bool
		wantLen  int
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

func TestGetJunctionTableNameEdgeCases(t *testing.T) {
	tests := []struct {
		name      string
		model1    string
		model2    string
		fieldName string
		expected  string
	}{
		{
			name:      "dotted model names",
			model1:    "module.model",
			model2:    "other.model",
			fieldName: "relation_ids",
			expected:  "module_model_other_model_relation_ids_rel",
		},
		{
			name:      "underscored field name",
			model1:    "sale.order",
			model2:    "product.product",
			fieldName: "product_variant_ids",
			expected:  "sale_order_product_product_product_variant_ids_rel",
		},
		{
			name:      "simple names",
			model1:    "users",
			model2:    "roles",
			fieldName: "role_ids",
			expected:  "users_roles_role_ids_rel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getJunctionTableName(tt.model1, tt.model2, tt.fieldName)
			if result != tt.expected {
				t.Errorf("getJunctionTableName(%q, %q, %q) = %q, want %q",
					tt.model1, tt.model2, tt.fieldName, result, tt.expected)
			}
		})
	}
}
