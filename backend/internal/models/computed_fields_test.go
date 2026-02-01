package models

import (
	"testing"
)

func TestGetFloat64(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
		ok       bool
	}{
		{"float64", 3.14, 3.14, true},
		{"float32", float32(2.5), 2.5, true},
		{"int", 42, 42.0, true},
		{"int64", int64(100), 100.0, true},
		{"int32", int32(7), 7.0, true},
		{"zero int", 0, 0.0, true},
		{"negative float64", -5.5, -5.5, true},
		{"negative int", -10, -10.0, true},
		{"zero float64", float64(0), 0.0, true},
		{"zero float32", float32(0), 0.0, true},

		{"string", "123", 0.0, false},
		{"nil", nil, 0.0, false},
		{"bool", true, 0.0, false},
		{"slice", []int{1, 2, 3}, 0.0, false},
		{"map", map[string]int{"a": 1}, 0.0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, ok := getFloat64(tt.input)
			if ok != tt.ok {
				t.Errorf("getFloat64(%v) ok = %v, want %v", tt.input, ok, tt.ok)
			}
			if result != tt.expected {
				t.Errorf("getFloat64(%v) = %v, want %v", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGetFloat64_Precision(t *testing.T) {
	// Test float32 to float64 conversion precision
	input := float32(1.5)
	result, ok := getFloat64(input)
	if !ok {
		t.Error("expected ok for float32")
	}
	if result != 1.5 {
		t.Errorf("float32(1.5) converted to %v", result)
	}
}

func TestGetFloat64_LargeNumbers(t *testing.T) {
	// Test large int64
	largeInt := int64(1e18)
	result, ok := getFloat64(largeInt)
	if !ok {
		t.Error("expected ok for large int64")
	}
	if result != float64(largeInt) {
		t.Errorf("large int64 conversion failed: got %v", result)
	}

	// Test large float64
	largeFloat := 1e100
	result, ok = getFloat64(largeFloat)
	if !ok {
		t.Error("expected ok for large float64")
	}
	if result != largeFloat {
		t.Errorf("large float64 conversion failed: got %v", result)
	}
}
