package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
