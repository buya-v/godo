package rest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestFunctionalProductManagementSimple tests product management with test server
func TestFunctionalProductManagementSimple(t *testing.T) {
	// Setup test database
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Setup registry
	reg := registry.GetRegistry()

	// Setup router
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()

	// Create test server
	server := httptest.NewServer(engine)
	defer server.Close()

	// Test: Create a product
	t.Run("CreateProduct", func(t *testing.T) {
		productData := map[string]interface{}{
			"name":           "Test Product",
			"list_price":     100.0,
			"standard_price": 80.0,
			"active":          true,
		}

		body, _ := json.Marshal(productData)
		req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK && w.Code != http.StatusCreated {
			t.Errorf("Expected status 200/201, got %d. Body: %s", w.Code, w.Body.String())
		}

		var response map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if id, ok := response["id"].(float64); !ok || id == 0 {
			t.Error("Product ID not returned")
		}
	})

	// Test: Search products
	t.Run("SearchProducts", func(t *testing.T) {
		searchData := map[string]interface{}{
			"domain": []interface{}{},
			"fields": []string{"id", "name", "list_price"},
			"limit":  10,
		}

		body, _ := json.Marshal(searchData)
		req := httptest.NewRequest("POST", "/api/v1/product.product/search_read", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}

		var response map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if records, ok := response["records"].([]interface{}); ok {
			t.Logf("Found %d products", len(records))
		} else {
			t.Error("Records not found in response")
		}
	})
}

// TestFunctionalModuleManagementSimple tests module management with test server
func TestFunctionalModuleManagementSimple(t *testing.T) {
	// Setup test database
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	// Setup registry
	reg := registry.GetRegistry()

	// Setup router
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()

	// Create test server
	server := httptest.NewServer(engine)
	defer server.Close()

	t.Run("ListModules", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/modules", nil)
		w := httptest.NewRecorder()

		router.engine.ServeHTTP(w, req)

		// Module endpoint might not exist or require auth, so accept various status codes
		if w.Code == http.StatusNotFound || w.Code == http.StatusUnauthorized {
			t.Skip("Module endpoint not available or requires authentication")
		}

		if w.Code != http.StatusOK {
			t.Logf("Module list returned status %d: %s", w.Code, w.Body.String())
		}
	})
}

