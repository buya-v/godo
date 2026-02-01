package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetWorkflow_ModelNotFound(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/nonexistent.model", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}

	// Just verify we got a 404 - the error format may vary
	_ = json.Unmarshal // used in other tests
}

func TestGetAvailableTransitions_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/abc/transitions", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestExecuteTransition_MissingToState(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	body := `{}`
	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/1/execute",
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestGetWorkflowHistory_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/res.partner/notanumber/history", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestGetWorkflow_NoWorkflowDefined(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// res.partner likely doesn't have a workflow defined
	req := httptest.NewRequest("GET", "/api/v1/workflow/res.partner", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 200 with workflow: null
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}
	if response["model"] != "res.partner" {
		t.Errorf("Expected model 'res.partner', got %v", response["model"])
	}
}

func TestGetWorkflowHistory_ModelNotFound(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/nonexistent.model/1/history", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}
}

func TestExecuteTransition_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	body := `{"to_state": "confirmed"}`
	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/xyz/execute",
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}
