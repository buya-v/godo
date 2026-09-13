package operations

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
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
		{"a_ids", "a_id"},                             // Shortest valid _ids suffix
		{"ab_ids", "ab_id"},                           // 2 char prefix
		{"abc_ids", "abc_id"},                         // 3 char prefix
		{"_ids", "_ids_id"},                           // Edge case: just _ids
		{"line_item_ids", "line_item_id"},             // Multiple underscores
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

func TestHandleOne2manyFieldsModelNotFound(t *testing.T) {
	reg := newTestO2MRegistry()

	values := map[string]interface{}{
		"name":     "test",
		"line_ids": []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}},
	}

	// With model not in registry, should return values unchanged
	result, err := HandleOne2manyFields(nil, nil, reg, nil, nil, "nonexistent.model", 1, values)
	if err != nil {
		t.Errorf("HandleOne2manyFields with model not found should not error: %v", err)
	}

	if result == nil {
		t.Error("Result should not be nil")
	}

	// Values should be returned as-is
	if result["name"] != "test" {
		t.Errorf("Expected name 'test', got %v", result["name"])
	}
}

func TestHandleOne2manyFieldsSeparatesFields(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()

	// Test with values that DON'T contain one2many fields
	values := map[string]interface{}{
		"name":  "test order",
		"total": 100.0,
	}

	result, err := HandleOne2manyFields(nil, nil, reg, nil, nil, "sale.order", 1, values)
	if err != nil {
		t.Errorf("HandleOne2manyFields should not error for non-o2m fields: %v", err)
	}

	if result["name"] != "test order" {
		t.Errorf("Expected name 'test order', got %v", result["name"])
	}
	if result["total"] != 100.0 {
		t.Errorf("Expected total 100.0, got %v", result["total"])
	}
}

func TestHandleOne2manyFieldsRelationNotFound(t *testing.T) {
	// Create registry with one2many field pointing to non-existent model
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "nonexistent.model", "", "", "", nil),
	}
	model := registry.NewModel("test.order", "test_order", "Test Order", "base", fields)
	reg.Register(model)

	values := map[string]interface{}{
		"name":     "test",
		"line_ids": []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}},
	}

	_, err := HandleOne2manyFields(nil, nil, reg, nil, nil, "test.order", 1, values)
	if err == nil {
		t.Error("Expected error for relation not found")
	}
	if err != nil && !containsString(err.Error(), "relation model") {
		t.Errorf("Expected error about relation model, got: %v", err)
	}
}

func TestProcessOne2manyFieldNoRelation(t *testing.T) {
	reg := registry.NewRegistry()

	// Create a field with no relation set
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "", "", "", "", nil), // No relation
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)

	field := fields["line_ids"]
	value := []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}}

	// Create a dummy relation model def (will fail earlier due to empty relation)
	relationModelDef := model

	err := processOne2manyField(nil, nil, reg, nil, nil, "test.model", "line_ids", field, relationModelDef, 1, value)
	if err == nil {
		t.Error("Expected error for field with no relation")
	}
	if err != nil && !containsString(err.Error(), "has no relation") {
		t.Errorf("Expected error about no relation, got: %v", err)
	}
}

func TestProcessOne2manyFieldInverseFieldNotFound(t *testing.T) {
	reg := registry.NewRegistry()

	// Create parent model with one2many field
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.line", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.order", "test_order", "Test Order", "base", parentFields)
	reg.Register(parentModel)

	// Create line model WITHOUT the expected inverse field (line_id)
	lineFields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		// Missing "line_id" field
	}
	lineModel := registry.NewModel("test.line", "test_line", "Test Line", "base", lineFields)
	reg.Register(lineModel)

	field := parentFields["line_ids"]
	value := []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}}

	err := processOne2manyField(nil, nil, reg, nil, nil, "test.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for inverse field not found")
	}
	if err != nil && !containsString(err.Error(), "inverse field") {
		t.Errorf("Expected error about inverse field, got: %v", err)
	}
}

func TestProcessOne2manyFieldInverseFieldWrongType(t *testing.T) {
	reg := registry.NewRegistry()

	// Create parent model with one2many field
	parentFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Lines", false, false, false, "test.line", "", "", "", nil),
	}
	parentModel := registry.NewModel("test.order", "test_order", "Test Order", "base", parentFields)
	reg.Register(parentModel)

	// Create line model with inverse field as wrong type (not many2one)
	lineFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "char", "Line ID", false, false, false, "", "", "", "", nil), // Wrong type!
	}
	lineModel := registry.NewModel("test.line", "test_line", "Test Line", "base", lineFields)
	reg.Register(lineModel)

	field := parentFields["line_ids"]
	value := []interface{}{[]interface{}{0, 0, map[string]interface{}{"name": "line"}}}

	err := processOne2manyField(nil, nil, reg, nil, nil, "test.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for inverse field wrong type")
	}
	if err != nil && !containsString(err.Error(), "must be many2one") {
		t.Errorf("Expected error about many2one type, got: %v", err)
	}
}

func TestProcessOne2manyFieldInvalidValueFormat(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Invalid value (not an array of arrays)
	value := "invalid"

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for invalid value format")
	}
	if err != nil && !containsString(err.Error(), "invalid one2many value format") {
		t.Errorf("Expected error about invalid format, got: %v", err)
	}
}

func TestProcessOne2manyFieldUnknownCommand(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Unknown command type (99)
	value := []interface{}{[]interface{}{99, 0}}

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for unknown command")
	}
	if err != nil && !containsString(err.Error(), "unknown one2many command") {
		t.Errorf("Expected error about unknown command, got: %v", err)
	}
}

func TestProcessOne2manyFieldCreateMissingValues(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Create command without values (command 0 needs 3 elements)
	value := []interface{}{[]interface{}{0, 0}} // Missing values map

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for create command missing values")
	}
	if err != nil && !containsString(err.Error(), "create command requires values") {
		t.Errorf("Expected error about create requires values, got: %v", err)
	}
}

func TestProcessOne2manyFieldUpdateMissingValues(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Update command without values (command 1 needs 3 elements)
	value := []interface{}{[]interface{}{1, 5}} // Missing values map

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for update command missing values")
	}
	if err != nil && !containsString(err.Error(), "update command requires id and values") {
		t.Errorf("Expected error about update requires id and values, got: %v", err)
	}
}

func TestProcessOne2manyFieldDeleteMissingID(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Delete command without ID (command 2 needs at least 2 elements)
	value := []interface{}{[]interface{}{2}} // Missing ID

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for delete command missing id")
	}
	if err != nil && !containsString(err.Error(), "delete command requires id") {
		t.Errorf("Expected error about delete requires id, got: %v", err)
	}
}

func TestProcessOne2manyFieldLinkMissingID(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Link command without ID (command 4 needs at least 2 elements)
	value := []interface{}{[]interface{}{4}} // Missing ID

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for link command missing id")
	}
	if err != nil && !containsString(err.Error(), "link command requires id") {
		t.Errorf("Expected error about link requires id, got: %v", err)
	}
}

func TestProcessOne2manyFieldUnlinkMissingID(t *testing.T) {
	reg := newTestO2MRegistryWithRelation()
	parentModel, _ := reg.Get("sale.order")
	lineModel, _ := reg.Get("sale.order.line")
	field := parentModel.Fields()["line_ids"]

	// Command 3 (unlink one child) without an id. Command 5 is CLEAR and
	// accepts an empty payload, so it no longer errors here.
	value := []interface{}{[]interface{}{3}} // Missing ID

	err := processOne2manyField(nil, nil, reg, nil, nil, "sale.order", "line_ids", field, lineModel, 1, value)
	if err == nil {
		t.Error("Expected error for unlink command missing id")
	}
	if err != nil && !containsString(err.Error(), "unlink command requires id") {
		t.Errorf("Expected error about unlink requires id, got: %v", err)
	}
}

// containsString is a helper to check if a string contains a substring
func containsString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Helper to create a test registry
func newTestO2MRegistry() *registry.Registry {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
	}
	model := registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
	reg.Register(model)
	return reg
}

// Helper to create a test registry with one2many field
func newTestO2MRegistryWithRelation() *registry.Registry {
	reg := registry.NewRegistry()

	// Register sale.order with line_ids one2many
	orderFields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"total":    registry.NewField("total", "float", "Total", false, false, false, "", "", "", "", nil),
		"line_ids": registry.NewField("line_ids", "one2many", "Order Lines", false, false, false, "sale.order.line", "", "", "", nil),
	}
	orderModel := registry.NewModel("sale.order", "sale_order", "Sale Order", "sale", orderFields)
	reg.Register(orderModel)

	// Register sale.order.line with line_id many2one
	// Note: inverse field name is inferred from "line_ids" -> "line_id"
	lineFields := map[string]*registry.Field{
		"id":      registry.NewField("id", "integer", "ID", true, false, false, "", "", "", "", nil),
		"name":    registry.NewField("name", "char", "Name", false, false, false, "", "", "", "", nil),
		"line_id": registry.NewField("line_id", "many2one", "Order", false, false, false, "sale.order", "", "", "", nil),
		"qty":     registry.NewField("qty", "float", "Quantity", false, false, false, "", "", "", "", nil),
	}
	lineModel := registry.NewModel("sale.order.line", "sale_order_line", "Sale Order Line", "sale", lineFields)
	reg.Register(lineModel)

	return reg
}
