package modules

import (
	"testing"
)

func TestFieldConverter_ConvertFieldValue_Nil(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue(nil, "char")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestFieldConverter_ConvertFieldValue_EmptyString(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("", "char")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Char(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("hello world", "char")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "hello world" {
		t.Errorf("expected 'hello world', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Text(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("long text content", "text")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "long text content" {
		t.Errorf("expected 'long text content', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Html(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("<p>HTML content</p>", "html")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "<p>HTML content</p>" {
		t.Errorf("expected '<p>HTML content</p>', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Integer(t *testing.T) {
	fc := &FieldConverter{}

	tests := []struct {
		name     string
		input    interface{}
		expected int64
	}{
		{"string integer", "42", 42},
		{"int", 100, 100},
		{"negative", "-5", -5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fc.ConvertFieldValue(tt.input, "integer")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("expected %d, got %v", tt.expected, result)
			}
		})
	}
}

func TestFieldConverter_ConvertFieldValue_Integer_Invalid(t *testing.T) {
	fc := &FieldConverter{}
	_, err := fc.ConvertFieldValue("not a number", "integer")
	if err == nil {
		t.Error("expected error for invalid integer")
	}
}

func TestFieldConverter_ConvertFieldValue_Float(t *testing.T) {
	fc := &FieldConverter{}

	tests := []struct {
		name     string
		input    interface{}
		expected float64
	}{
		{"string float", "3.14", 3.14},
		{"integer as float", "42", 42.0},
		{"negative float", "-1.5", -1.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fc.ConvertFieldValue(tt.input, "float")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("expected %f, got %v", tt.expected, result)
			}
		})
	}
}

func TestFieldConverter_ConvertFieldValue_Monetary(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("99.99", "monetary")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != 99.99 {
		t.Errorf("expected 99.99, got %v", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Float_Invalid(t *testing.T) {
	fc := &FieldConverter{}
	_, err := fc.ConvertFieldValue("not a float", "float")
	if err == nil {
		t.Error("expected error for invalid float")
	}
}

func TestFieldConverter_ConvertFieldValue_Boolean(t *testing.T) {
	fc := &FieldConverter{}

	trueValues := []interface{}{"True", "true", "1", "t"}
	for _, v := range trueValues {
		result, err := fc.ConvertFieldValue(v, "boolean")
		if err != nil {
			t.Fatalf("unexpected error for %v: %v", v, err)
		}
		if result != true {
			t.Errorf("expected true for input '%v', got %v", v, result)
		}
	}

	falseValues := []interface{}{"False", "false", "0", "f"}
	for _, v := range falseValues {
		result, err := fc.ConvertFieldValue(v, "boolean")
		if err != nil {
			t.Fatalf("unexpected error for %v: %v", v, err)
		}
		if result != false {
			t.Errorf("expected false for input '%v', got %v", v, result)
		}
	}
}

func TestFieldConverter_ConvertFieldValue_Boolean_Invalid(t *testing.T) {
	fc := &FieldConverter{}
	_, err := fc.ConvertFieldValue("maybe", "boolean")
	if err == nil {
		t.Error("expected error for invalid boolean")
	}
}

func TestFieldConverter_ConvertFieldValue_Date(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("2024-01-15", "date")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "2024-01-15" {
		t.Errorf("expected '2024-01-15', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Date_Invalid(t *testing.T) {
	fc := &FieldConverter{}
	_, err := fc.ConvertFieldValue("01-15-2024", "date")
	if err == nil {
		t.Error("expected error for invalid date format")
	}
}

func TestFieldConverter_ConvertFieldValue_Datetime(t *testing.T) {
	fc := &FieldConverter{}

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"standard format", "2024-01-15 10:30:00", "2024-01-15 10:30:00"},
		{"ISO 8601 with Z", "2024-01-15T10:30:00Z", "2024-01-15 10:30:00"},
		{"ISO 8601 without Z", "2024-01-15T10:30:00", "2024-01-15 10:30:00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := fc.ConvertFieldValue(tt.input, "datetime")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result != tt.expected {
				t.Errorf("expected '%s', got '%v'", tt.expected, result)
			}
		})
	}
}

func TestFieldConverter_ConvertFieldValue_Datetime_Invalid(t *testing.T) {
	fc := &FieldConverter{}
	_, err := fc.ConvertFieldValue("not a datetime", "datetime")
	if err == nil {
		t.Error("expected error for invalid datetime format")
	}
}

func TestFieldConverter_ConvertFieldValue_Many2one(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("ref_partner_123", "many2one")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "ref_partner_123" {
		t.Errorf("expected 'ref_partner_123', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_One2many(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("some_ids", "one2many")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "some_ids" {
		t.Errorf("expected 'some_ids', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Many2many(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("tag_ids", "many2many")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "tag_ids" {
		t.Errorf("expected 'tag_ids', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Selection(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("draft", "selection")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "draft" {
		t.Errorf("expected 'draft', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Binary(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("SGVsbG8gV29ybGQ=", "binary")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "SGVsbG8gV29ybGQ=" {
		t.Errorf("expected 'SGVsbG8gV29ybGQ=', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_Json(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue(`{"key": "value"}`, "json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != `{"key": "value"}` {
		t.Errorf("expected '{\"key\": \"value\"}', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_UnknownType(t *testing.T) {
	fc := &FieldConverter{}
	result, err := fc.ConvertFieldValue("some value", "unknown_type")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Unknown types should return as string
	if result != "some value" {
		t.Errorf("expected 'some value', got '%v'", result)
	}
}

func TestFieldConverter_ConvertFieldValue_WhitespaceHandling(t *testing.T) {
	fc := &FieldConverter{}

	// Whitespace should be trimmed
	result, err := fc.ConvertFieldValue("  42  ", "integer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != int64(42) {
		t.Errorf("expected 42, got %v", result)
	}

	// Only whitespace should be treated as empty
	result, err = fc.ConvertFieldValue("   ", "char")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil for whitespace-only string, got %v", result)
	}
}

func TestNewFieldConverter(t *testing.T) {
	fc := NewFieldConverter(nil)
	if fc == nil {
		t.Fatal("expected non-nil field converter")
	}
	if fc.registry != nil {
		t.Error("expected nil registry")
	}
}
