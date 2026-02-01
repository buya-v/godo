package rest

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func createTestModel() *registry.Model {
	fields := map[string]*registry.Field{
		"id":       registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":     registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email":    registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"age":      registry.NewField("age", "integer", "Age", false, false, true, "", "", "", "", nil),
		"price":    registry.NewField("price", "float", "Price", false, false, true, "", "", "", "", nil),
		"active":   registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"date":     registry.NewField("date", "date", "Date", false, false, true, "", "", "", "", nil),
		"notes":    registry.NewField("notes", "text", "Notes", false, false, true, "", "", "", "", nil),
		"partner":  registry.NewField("partner", "many2one", "Partner", false, false, true, "res.partner", "", "", "", nil),
	}
	return registry.NewModel("test.model", "test_model", "Test Model", "base", fields)
}

func TestValidateFieldType_Integer(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["age"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"int", 42, false},
		{"int32", int32(42), false},
		{"int64", int64(42), false},
		{"float64 whole", float64(42), false},
		{"float64 decimal", 42.5, true},
		{"string valid", "42", false},
		{"string invalid", "not a number", true},
		{"bool", true, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Float(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["price"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"float64", 3.14, false},
		{"float32", float32(3.14), false},
		{"int", 42, false},
		{"int64", int64(42), false},
		{"string valid", "3.14", false},
		{"string invalid", "not a number", true},
		{"bool", true, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Boolean(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["active"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"bool true", true, false},
		{"bool false", false, false},
		{"string true", "true", false},
		{"string false", "false", false},
		{"string 1", "1", false},
		{"string 0", "0", false},
		{"string TRUE", "TRUE", false},
		{"string FALSE", "FALSE", false},
		{"string invalid", "yes", true},
		{"int", 1, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Char(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["name"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"string", "hello", false},
		{"empty string", "", false},
		{"int", 42, true},
		{"bool", true, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Text(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["notes"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"string", "long text content", false},
		{"empty string", "", false},
		{"int", 42, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Date(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["date"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"date string", "2024-01-15", false},
		{"datetime string", "2024-01-15 10:30:00", false},
		{"int", 42, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateFieldType_Many2one(t *testing.T) {
	model := createTestModel()
	field := model.Fields()["partner"]

	tests := []struct {
		name    string
		value   interface{}
		wantErr bool
	}{
		{"int", 42, false},
		{"int64", int64(42), false},
		{"float64 whole", float64(42), false},
		{"float64 decimal", 42.5, true},
		{"string valid", "42", false},
		{"string invalid", "not a number", true},
		{"bool", true, true},
		{"nil", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFieldType(field, tt.value)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateFieldType() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateRecord(t *testing.T) {
	model := createTestModel()

	tests := []struct {
		name    string
		values  map[string]interface{}
		wantErr bool
	}{
		{
			"valid record",
			map[string]interface{}{"name": "Test", "age": 25, "active": true},
			false,
		},
		{
			"missing required field is ok (not provided)",
			// ValidateRecord only validates provided fields, doesn't check for missing ones
			map[string]interface{}{"age": 25},
			false,
		},
		{
			"required field empty",
			map[string]interface{}{"name": "", "age": 25},
			true,
		},
		{
			"required field nil",
			map[string]interface{}{"name": nil, "age": 25},
			true,
		},
		{
			"invalid type for field",
			map[string]interface{}{"name": "Test", "age": "not a number"},
			true,
		},
		{
			"unknown field allowed",
			map[string]interface{}{"name": "Test", "unknown_field": "value"},
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRecord(model, tt.values)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateRecord() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestConvertBooleanFields(t *testing.T) {
	model := createTestModel()

	tests := []struct {
		name     string
		values   map[string]interface{}
		expected map[string]interface{}
	}{
		{
			"int 1 to true",
			map[string]interface{}{"active": int(1), "name": "Test"},
			map[string]interface{}{"active": true, "name": "Test"},
		},
		{
			"int 0 to false",
			map[string]interface{}{"active": int(0), "name": "Test"},
			map[string]interface{}{"active": false, "name": "Test"},
		},
		{
			"int64 1 to true",
			map[string]interface{}{"active": int64(1)},
			map[string]interface{}{"active": true},
		},
		{
			"float64 1.0 to true",
			map[string]interface{}{"active": float64(1.0)},
			map[string]interface{}{"active": true},
		},
		{
			"float64 0.0 to false",
			map[string]interface{}{"active": float64(0.0)},
			map[string]interface{}{"active": false},
		},
		{
			"bool stays bool",
			map[string]interface{}{"active": true},
			map[string]interface{}{"active": true},
		},
		{
			"non-boolean fields unchanged",
			map[string]interface{}{"name": "Test", "age": 25},
			map[string]interface{}{"name": "Test", "age": 25},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertBooleanFields(model, tt.values)
			for key, expectedVal := range tt.expected {
				if result[key] != expectedVal {
					t.Errorf("key %s: got %v, want %v", key, result[key], expectedVal)
				}
			}
		})
	}
}

func TestConvertBooleanFields_AllIntTypes(t *testing.T) {
	model := createTestModel()

	// Test all integer types for boolean conversion
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"int", int(1), true},
		{"int8", int8(1), true},
		{"int16", int16(1), true},
		{"int32", int32(1), true},
		{"int64", int64(1), true},
		{"float32", float32(1.0), true},
		{"float64", float64(1.0), true},
		{"int zero", int(0), false},
		{"int8 zero", int8(0), false},
		{"int16 zero", int16(0), false},
		{"int32 zero", int32(0), false},
		{"int64 zero", int64(0), false},
		{"float32 zero", float32(0.0), false},
		{"float64 zero", float64(0.0), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values := map[string]interface{}{"active": tt.value}
			result := convertBooleanFields(model, values)
			if result["active"] != tt.expected {
				t.Errorf("convertBooleanFields() active = %v, want %v", result["active"], tt.expected)
			}
		})
	}
}
