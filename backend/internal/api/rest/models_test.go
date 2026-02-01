package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormatModelName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple model", "res.partner", "Partner"},
		{"dotted model", "product.product", "Product"},
		{"three parts", "sale.order.line", "Line"},
		{"single part", "partner", "Partner"},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatModelName(tt.input)
			if result != tt.expected {
				t.Errorf("formatModelName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestSplitString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		delim    byte
		expected int
	}{
		{"dot separated", "res.partner", '.', 2},
		{"triple dot", "sale.order.line", '.', 3},
		{"no delimiter", "partner", '.', 1},
		{"empty string", "", '.', 1},
		{"comma separated", "a,b,c", ',', 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitString(tt.input, tt.delim)
			if len(result) != tt.expected {
				t.Errorf("splitString(%q, %q) returned %d parts, want %d", tt.input, string(tt.delim), len(result), tt.expected)
			}
		})
	}
}

func TestGetModelInfo(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test existing model
	req := httptest.NewRequest("GET", "/api/v1/meta/models/res.users", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["model"] != "res.users" {
		t.Errorf("Expected model 'res.users', got '%v'", response["model"])
	}

	// Test non-existent model
	req = httptest.NewRequest("GET", "/api/v1/meta/models/really.non.existent.model.name", nil)
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}
