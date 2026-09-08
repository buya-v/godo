package domain

import (
	"testing"
)

func TestParseString_Empty(t *testing.T) {
	domain, err := ParseString("")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(domain) != 0 {
		t.Errorf("expected empty domain, got %v", domain)
	}
}

func TestParseString_JSONFormat(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{"single condition", `[["name", "=", "test"]]`, 1},
		{"multiple conditions", `[["name", "=", "test"], ["active", "=", true]]`, 2},
		{"with and operator", `[["name", "=", "test"], "&", ["active", "=", true]]`, 3},
		{"with or operator", `["|", ["name", "=", "test"], ["name", "=", "other"]]`, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := ParseString(tt.input)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if len(domain) != tt.expected {
				t.Errorf("expected %d elements, got %d", tt.expected, len(domain))
			}
		})
	}
}

func TestParseString_PythonFormat(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{"single condition", "[('name', '=', 'test')]", 1},
		{"multiple conditions", "[('name', '=', 'test'), ('active', '=', True)]", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := ParseString(tt.input)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if len(domain) != tt.expected {
				t.Errorf("expected %d elements, got %d", tt.expected, len(domain))
			}
		})
	}
}

func TestParseString_InvalidFormat(t *testing.T) {
	_, err := ParseString("not a domain")
	if err == nil {
		t.Error("expected error for invalid format")
	}
}

func TestParseString_EmptyBrackets(t *testing.T) {
	domain, err := ParseString("[]")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(domain) != 0 {
		t.Errorf("expected empty domain, got %v", domain)
	}
}

func TestParseString_EmptyBracketsWithSpaces(t *testing.T) {
	domain, err := ParseString("[  ]")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(domain) != 0 {
		t.Errorf("expected empty domain, got %v", domain)
	}
}

func TestParseTupleFields(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{"simple fields", "'name', '=', 'test'", []string{"name", "=", "test"}},
		{"double quotes", `"name", "=", "test"`, []string{"name", "=", "test"}},
		{"mixed quotes", `'name', "=", 'test'`, []string{"name", "=", "test"}},
		{"numeric value", "'id', '=', 42", []string{"id", "=", "42"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := parseTupleFields(tt.input)
			if len(fields) != len(tt.expected) {
				t.Errorf("expected %d fields, got %d", len(tt.expected), len(fields))
				return
			}
			for i, f := range fields {
				if f != tt.expected[i] {
					t.Errorf("field %d: expected '%s', got '%s'", i, tt.expected[i], f)
				}
			}
		})
	}
}

func TestParseValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected interface{}
	}{
		{"quoted string single", "'hello'", "hello"},
		{"quoted string double", `"hello"`, "hello"},
		{"integer", "42", int64(42)},
		{"negative integer", "-10", int64(-10)},
		{"float", "3.14", 3.14},
		{"boolean true", "True", true},
		{"boolean true lower", "true", true},
		{"boolean false", "False", false},
		{"boolean false lower", "false", false},
		{"unquoted string", "hello", "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseValue(tt.input)
			if result != tt.expected {
				t.Errorf("expected %v (%T), got %v (%T)", tt.expected, tt.expected, result, result)
			}
		})
	}
}

func TestParseString_ValueTypes(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectedValue interface{}
	}{
		{"integer value", `[["id", "=", 42]]`, float64(42)}, // JSON unmarshals numbers as float64
		{"string value", `[["name", "=", "test"]]`, "test"},
		{"boolean true", `[["active", "=", true]]`, true},
		{"boolean false", `[["active", "=", false]]`, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := ParseString(tt.input)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if len(domain) != 1 {
				t.Errorf("expected 1 element, got %d", len(domain))
				return
			}
			condition, ok := domain[0].([]interface{})
			if !ok {
				t.Errorf("expected condition array, got %T", domain[0])
				return
			}
			if len(condition) != 3 {
				t.Errorf("expected 3 parts in condition, got %d", len(condition))
				return
			}
			if condition[2] != tt.expectedValue {
				t.Errorf("expected value %v (%T), got %v (%T)", tt.expectedValue, tt.expectedValue, condition[2], condition[2])
			}
		})
	}
}

func TestParseString_Operators(t *testing.T) {
	operators := []string{"=", "=?", "!=", "<", ">", "<=", ">=", "like", "ilike", "not like", "not ilike", "=like", "=ilike", "in", "not in"}

	for _, op := range operators {
		t.Run(op, func(t *testing.T) {
			input := `[["name", "` + op + `", "test"]]`
			domain, err := ParseString(input)
			if err != nil {
				t.Errorf("unexpected error for operator %s: %v", op, err)
				return
			}
			if len(domain) != 1 {
				t.Errorf("expected 1 element, got %d", len(domain))
			}
		})
	}
}

func TestParseString_ComplexDomain(t *testing.T) {
	input := `["|", ["name", "ilike", "test"], "&", ["active", "=", true], ["id", ">", 10]]`
	domain, err := ParseString(input)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if len(domain) != 5 {
		t.Errorf("expected 5 elements, got %d", len(domain))
	}
}
