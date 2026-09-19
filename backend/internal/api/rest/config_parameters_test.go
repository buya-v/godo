package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/config"
)

func TestConfigParameters(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	// Initialize parameter service for tests
	config.InitParameterService(pool)

	// Use unique key to avoid conflicts with parallel tests
	uniqueKey := fmt.Sprintf("test.param_%d", time.Now().UnixNano())

	// Ensure the godo-only active column is absent (REF-001h)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "ALTER TABLE ir_config_parameter DROP COLUMN IF EXISTS active"); err != nil {
		t.Logf("Failed to alter table ir_config_parameter: %v", err)
	}

	// Test SetConfigParameter
	reqBody := map[string]interface{}{
		"key":   uniqueKey,
		"value": "test-value",
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/config_parameter", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("SetConfigParameter: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Test ListConfigParameters
	req = httptest.NewRequest("GET", "/api/v1/config_parameter", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListConfigParameters: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var listResp struct {
		Records []map[string]interface{} `json:"records"`
	}
	json.Unmarshal(w.Body.Bytes(), &listResp)
	found := false
	for _, r := range listResp.Records {
		if r["key"] == uniqueKey {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected %s in list", uniqueKey)
	}

	// Test GetConfigParameter
	req = httptest.NewRequest("GET", "/api/v1/config_parameter/"+uniqueKey, nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetConfigParameter: Expected status 200, got %d", w.Code)
	}

	var getResp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &getResp)
	if getResp["value"] != "test-value" {
		t.Errorf("Expected value 'test-value', got '%v'", getResp["value"])
	}

	// Test DeleteConfigParameter
	req = httptest.NewRequest("DELETE", "/api/v1/config_parameter/"+uniqueKey, nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DeleteConfigParameter: Expected status 200, got %d", w.Code)
	}

	// Verify deletion
	req = httptest.NewRequest("GET", "/api/v1/config_parameter/"+uniqueKey, nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 after deletion, got %d", w.Code)
	}
}
