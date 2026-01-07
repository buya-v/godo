package operations

import (
	"testing"
)

func TestInferInverseFieldName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"line_ids", "line_id"},
		{"order_line_ids", "order_line_id"},
		{"tag_ids", "tag_id"},
		{"groups_ids", "groups_id"},
		{"category_ids", "category_id"},
		// Edge cases
		{"ids", "ids_id"},   // Too short to match _ids (needs 5+ chars)
		{"id", "id_id"},     // No _ids suffix
		{"name", "name_id"}, // No _ids suffix
		{"x_ids", "x_id"},   // Minimum valid _ids
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := inferInverseFieldName(tt.input)
			if result != tt.expected {
				t.Errorf("inferInverseFieldName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseOne2manyCommands(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		wantOk  bool
		wantLen int
	}{
		{
			name: "create command",
			input: []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": "test"}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "update command",
			input: []interface{}{
				[]interface{}{1, 5, map[string]interface{}{"name": "updated"}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "delete command",
			input: []interface{}{
				[]interface{}{2, 3},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "link command",
			input: []interface{}{
				[]interface{}{4, 7},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "unlink command",
			input: []interface{}{
				[]interface{}{5, 9},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "multiple commands",
			input: []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": "new"}},
				[]interface{}{1, 1, map[string]interface{}{"name": "upd"}},
				[]interface{}{2, 2},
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
				123,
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
			commands, ok := parseOne2manyCommands(tt.input)
			if ok != tt.wantOk {
				t.Errorf("parseOne2manyCommands() ok = %v, want %v", ok, tt.wantOk)
			}
			if ok && len(commands) != tt.wantLen {
				t.Errorf("parseOne2manyCommands() len = %d, want %d", len(commands), tt.wantLen)
			}
		})
	}
}

func TestParseOne2manyCommandsContent(t *testing.T) {
	// Test the actual content of parsed commands
	input := []interface{}{
		[]interface{}{0, 0, map[string]interface{}{"name": "new item", "qty": 10}},
		[]interface{}{1, 5, map[string]interface{}{"qty": 20}},
		[]interface{}{2, 3},
	}

	commands, ok := parseOne2manyCommands(input)
	if !ok {
		t.Fatal("Expected parseOne2manyCommands to succeed")
	}

	if len(commands) != 3 {
		t.Fatalf("Expected 3 commands, got %d", len(commands))
	}

	// Check create command
	createCmd := commands[0]
	if createCmd[0].(int) != 0 {
		t.Errorf("Create command type should be 0, got %v", createCmd[0])
	}
	createVals := createCmd[2].(map[string]interface{})
	if createVals["name"] != "new item" {
		t.Errorf("Create values name should be 'new item', got %v", createVals["name"])
	}

	// Check update command
	updateCmd := commands[1]
	if updateCmd[0].(int) != 1 {
		t.Errorf("Update command type should be 1, got %v", updateCmd[0])
	}
	if updateCmd[1].(int) != 5 {
		t.Errorf("Update command ID should be 5, got %v", updateCmd[1])
	}

	// Check delete command
	deleteCmd := commands[2]
	if deleteCmd[0].(int) != 2 {
		t.Errorf("Delete command type should be 2, got %v", deleteCmd[0])
	}
	if deleteCmd[1].(int) != 3 {
		t.Errorf("Delete command ID should be 3, got %v", deleteCmd[1])
	}
}

func TestHandleOne2manyFieldsNilRegistry(t *testing.T) {
	values := map[string]interface{}{
		"name":     "test",
		"line_ids": []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}},
	}

	// With nil registry, should return values unchanged
	result, err := HandleOne2manyFields(nil, nil, nil, nil, nil, "sale.order", 1, values)
	if err != nil {
		t.Errorf("HandleOne2manyFields with nil registry should not error: %v", err)
	}

	if result == nil {
		t.Error("Result should not be nil")
	}

	// Values should be returned as-is
	if result["name"] != "test" {
		t.Errorf("Expected name 'test', got %v", result["name"])
	}
}

func TestParseOne2manyCommandsAllTypes(t *testing.T) {
	// Test all command types
	tests := []struct {
		name    string
		input   interface{}
		wantOk  bool
		wantLen int
	}{
		{
			name: "create with nested values",
			input: []interface{}{
				[]interface{}{0, 0, map[string]interface{}{
					"name":     "item",
					"quantity": 10,
					"price":    99.99,
				}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "update with partial values",
			input: []interface{}{
				[]interface{}{1, 5, map[string]interface{}{"name": "updated"}},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "delete single",
			input: []interface{}{
				[]interface{}{2, 3},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "link existing",
			input: []interface{}{
				[]interface{}{4, 7},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "unlink (clear reference)",
			input: []interface{}{
				[]interface{}{5, 9},
			},
			wantOk:  true,
			wantLen: 1,
		},
		{
			name: "complex mixed operations",
			input: []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": "new1"}},
				[]interface{}{0, 0, map[string]interface{}{"name": "new2"}},
				[]interface{}{1, 10, map[string]interface{}{"name": "upd1"}},
				[]interface{}{2, 5},
				[]interface{}{4, 15},
			},
			wantOk:  true,
			wantLen: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commands, ok := parseOne2manyCommands(tt.input)
			if ok != tt.wantOk {
				t.Errorf("parseOne2manyCommands() ok = %v, want %v", ok, tt.wantOk)
			}
			if ok && len(commands) != tt.wantLen {
				t.Errorf("parseOne2manyCommands() len = %d, want %d", len(commands), tt.wantLen)
			}
		})
	}
}

func TestInferInverseFieldNameEdgeCases(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"a_ids", "a_id"},       // Shortest valid _ids suffix
		{"ab_ids", "ab_id"},     // 2 char prefix
		{"abc_ids", "abc_id"},   // 3 char prefix
		{"_ids", "_ids_id"},     // Edge case: just _ids
		{"line_item_ids", "line_item_id"}, // Multiple underscores
		{"order_line_item_ids", "order_line_item_id"}, // Long name
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := inferInverseFieldName(tt.input)
			if result != tt.expected {
				t.Errorf("inferInverseFieldName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestParseOne2manyCommandsEmptyValues(t *testing.T) {
	// Test create command with empty values map
	input := []interface{}{
		[]interface{}{0, 0, map[string]interface{}{}},
	}

	commands, ok := parseOne2manyCommands(input)
	if !ok {
		t.Fatal("Expected parseOne2manyCommands to succeed")
	}

	if len(commands) != 1 {
		t.Fatalf("Expected 1 command, got %d", len(commands))
	}

	valuesMap := commands[0][2].(map[string]interface{})
	if len(valuesMap) != 0 {
		t.Errorf("Expected empty values map, got %d fields", len(valuesMap))
	}
}
