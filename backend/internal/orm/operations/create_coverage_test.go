package operations

import (
	"testing"
)

func TestToInt64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected int64
	}{
		{"int64", int64(42), 42},
		{"int", int(10), 10},
		{"int32", int32(5), 5},
		{"float64", float64(100.9), 100},
		{"float32", float32(50.5), 50},
		{"nil", nil, 0},
		{"string", "not a number", 0},
		{"bool", true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toInt64(tt.input)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestGetParentIDFromColumn(t *testing.T) {
	tests := []struct {
		name      string
		values    map[string]interface{}
		fieldName string
		expected  int64
	}{
		{
			name:      "field with _id suffix",
			values:    map[string]interface{}{"partner_id": int64(42)},
			fieldName: "partner_id",
			expected:  42,
		},
		{
			name:      "field without _id suffix - adds suffix",
			values:    map[string]interface{}{"partner_id": int64(100)},
			fieldName: "partner",
			expected:  100,
		},
		{
			name:      "field name directly as fallback",
			values:    map[string]interface{}{"partner": int64(50)},
			fieldName: "partner",
			expected:  50,
		},
		{
			name:      "field not found",
			values:    map[string]interface{}{"other_field": int64(10)},
			fieldName: "partner",
			expected:  0,
		},
		{
			name:      "empty values",
			values:    map[string]interface{}{},
			fieldName: "partner",
			expected:  0,
		},
		{
			name:      "int value",
			values:    map[string]interface{}{"company_id": int(25)},
			fieldName: "company_id",
			expected:  25,
		},
		{
			name:      "float64 value",
			values:    map[string]interface{}{"user_id": float64(77)},
			fieldName: "user_id",
			expected:  77,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getParentIDFromColumn(tt.values, tt.fieldName)
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		})
	}
}

func TestAllSameFields(t *testing.T) {
	tests := []struct {
		name     string
		records  []map[string]interface{}
		expected bool
	}{
		{
			name:     "empty",
			records:  []map[string]interface{}{},
			expected: true,
		},
		{
			name: "single record",
			records: []map[string]interface{}{
				{"name": "test", "value": 1},
			},
			expected: true,
		},
		{
			name: "same fields",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b", "value": 2},
			},
			expected: true,
		},
		{
			name: "different fields",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b", "extra": 2},
			},
			expected: false,
		},
		{
			name: "different field count",
			records: []map[string]interface{}{
				{"name": "a", "value": 1},
				{"name": "b"},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := allSameFields(tt.records)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}
