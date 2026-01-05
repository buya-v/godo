package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"godo/internal/testutil"

	"github.com/gin-gonic/gin"
)

// TestHealthEndpoint tests the detailed health endpoint with real DB
func TestHealthEndpoint(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	gin.SetMode(gin.TestMode)
	engine := gin.New()

	handler := NewHealthHandler(pool)
	engine.GET("/health", handler.Health)

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response HealthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Verify response structure
	if response.Status != "ok" {
		t.Errorf("Expected status 'ok', got '%s'", response.Status)
	}
	if response.Version == "" {
		t.Error("Expected version to be set")
	}
	if response.Uptime == "" {
		t.Error("Expected uptime to be set")
	}
	if response.Timestamp == 0 {
		t.Error("Expected timestamp to be set")
	}

	// Check system info
	if response.System.GoVersion == "" {
		t.Error("Expected Go version to be set")
	}
	if response.System.NumCPU == 0 {
		t.Error("Expected NumCPU to be > 0")
	}
	if response.System.NumGoroutine == 0 {
		t.Error("Expected NumGoroutine to be > 0")
	}

	// Check database health
	dbCheck, exists := response.Checks["database"]
	if !exists {
		t.Error("Expected 'database' check in response")
	} else if dbCheck.Status != "ok" {
		t.Errorf("Expected database status 'ok', got '%s'", dbCheck.Status)
	}

	// Check DB pool info
	if response.DBPool == nil {
		t.Error("Expected DBPool info to be present")
	} else {
		if response.DBPool.MaxConns == 0 {
			t.Error("Expected MaxConns to be > 0")
		}
	}
}

// TestHealthSimpleEndpoint tests the simple health endpoint
func TestHealthSimpleEndpoint(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	gin.SetMode(gin.TestMode)
	engine := gin.New()

	handler := NewHealthHandler(pool)
	engine.GET("/health/simple", handler.HealthSimple)

	req := httptest.NewRequest("GET", "/health/simple", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["status"] != "ok" {
		t.Errorf("Expected status 'ok', got '%v'", response["status"])
	}
	if response["timestamp"] == nil {
		t.Error("Expected timestamp to be set")
	}
}

// TestReadyEndpoint tests the readiness endpoint
func TestReadyEndpoint(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	gin.SetMode(gin.TestMode)
	engine := gin.New()

	handler := NewHealthHandler(pool)
	engine.GET("/ready", handler.Ready)

	req := httptest.NewRequest("GET", "/ready", nil)
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["status"] != "ready" {
		t.Errorf("Expected status 'ready', got '%v'", response["status"])
	}
}

// TestRouterInfo tests the API info endpoint
func TestRouterInfo(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Need to register the Info endpoint manually since setupTestRouter doesn't do it
	router.engine.GET("/api/v1", router.Info)

	req := httptest.NewRequest("GET", "/api/v1", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["message"] != "godo API" {
		t.Errorf("Expected message 'godo API', got '%v'", response["message"])
	}
	if response["version"] != "1.0.0" {
		t.Errorf("Expected version '1.0.0', got '%v'", response["version"])
	}

	endpoints, ok := response["endpoints"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'endpoints' to be a map")
	}

	expectedEndpoints := []string{"health", "api_base", "model_list", "model_read", "model_create", "model_update", "model_delete", "search_read", "call_method", "jsonrpc"}
	for _, ep := range expectedEndpoints {
		if _, exists := endpoints[ep]; !exists {
			t.Errorf("Expected endpoint '%s' to be listed", ep)
		}
	}
}

// TestListWithIncludeTotal tests the include_total query parameter
func TestListWithIncludeTotal(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/res.users?include_total=true", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	pagination, ok := response["pagination"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'pagination' in response when include_total=true")
	}

	if _, hasTotal := pagination["total"]; !hasTotal {
		t.Error("Expected 'total' in pagination")
	}
	if _, hasLimit := pagination["limit"]; !hasLimit {
		t.Error("Expected 'limit' in pagination")
	}
}

// TestListWithDomainFilter tests list with simple domain filter
func TestListWithDomainFilter(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Use field=value query param format (not domain JSON)
	req := httptest.NewRequest("GET", "/api/v1/res.users?active=true&limit=5", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["model"] != "res.users" {
		t.Errorf("Expected model 'res.users', got '%v'", response["model"])
	}
}

// TestCallMethodReturnsNotImplemented tests that CallMethod endpoint returns not implemented
func TestCallMethodReturnsNotImplemented(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("POST", "/api/v1/res.users/call_kw/any_method", nil)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// CallMethod is currently a TODO and returns 200 with "not implemented"
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)
	if response["message"] != "CallMethod not implemented" {
		t.Errorf("Expected 'CallMethod not implemented' message, got '%v'", response["message"])
	}
}
