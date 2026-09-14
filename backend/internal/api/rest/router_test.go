package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/models"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"
)

// routerTestCounter provides unique identifiers for test isolation
var routerTestCounter int64
var testModeOnce sync.Once

// uniqueLogin generates a unique login for test isolation
func uniqueLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&routerTestCounter, 1))
}

func setupTestRouter(t *testing.T) (*Router, *db.Pool) {
	testModeOnce.Do(func() { _ = os.Setenv("GODO_TEST", "1") })
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	testutil.RegisterTestModels(t, reg)

	// Register technical models if not present
	if !reg.Exists("ir.favorite") {
		fields := map[string]*registry.Field{
			"id":        registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"user_id":   registry.NewField("user_id", "integer", "User", true, false, false, "", "", "", "", nil),
			"res_model": registry.NewField("res_model", "char", "Model", true, false, false, "", "", "", "", nil),
			"res_id":    registry.NewField("res_id", "integer", "Resource ID", true, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.favorite", "ir_favorite", "Favorites", "", fields))
	}

	if !reg.Exists("ir.recent") {
		fields := map[string]*registry.Field{
			"id":       registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"user_id":  registry.NewField("user_id", "integer", "User", true, false, false, "", "", "", "", nil),
			"model_id": registry.NewField("model_id", "char", "Model", true, false, false, "", "", "", "", nil),
			"res_id":   registry.NewField("res_id", "integer", "Resource ID", true, false, false, "", "", "", "", nil),
			"res_name": registry.NewField("res_name", "char", "Name", false, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.recent", "ir_recent", "Recent Records", "", fields))
	}

	if !reg.Exists("ir.cron") {
		fields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"code": registry.NewField("code", "char", "Code", false, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.cron", "ir_cron", "Cron Jobs", "", fields))
	}

	if !reg.Exists("ir.sequence") {
		fields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"code": registry.NewField("code", "char", "Code", true, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.sequence", "ir_sequence", "Sequences", "", fields))
	}

	if !reg.Exists("ir.config_parameter") {
		fields := map[string]*registry.Field{
			"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"key":   registry.NewField("key", "char", "Key", true, false, false, "", "", "", "", nil),
			"value": registry.NewField("value", "char", "Value", false, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.config_parameter", "ir_config_parameter", "System Parameters", "", fields))
	}

	_ = models.RegisterMethods(pool, reg)

	gin.SetMode(gin.TestMode)
	engine := gin.New()

	// Add middleware to inject user ID from Bearer token in tests
	engine.Use(func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimPrefix(authHeader, "Bearer ")
			var uid int64
			if id, err := strconv.ParseInt(token, 10, 64); err == nil {
				uid = id
			} else if token == "admin" {
				uid = 1
			}

			if uid > 0 {
				c.Set("uid", uid)

				// Sync to request context for security package
				ctx := c.Request.Context()
				ctx = security.WithUserID(ctx, uid)
				if uid == 1 {
					ctx = security.WithSuperuser(ctx, true)
				}
				c.Request = c.Request.WithContext(ctx)
			}
		}
		c.Next()
	})

	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()

	return router, pool
}

func TestList(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test records with unique logins
	ctx := context.Background()
	login1 := uniqueLogin("user1")
	login2 := uniqueLogin("user2")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "User 1", login1, login1+"@test.com", true,
		"User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test GET /api/v1/res.users
	req := httptest.NewRequest("GET", "/api/v1/res.users", nil)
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

	records, ok := response["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' to be an array")
	}

	if len(records) < 2 {
		t.Errorf("Expected at least 2 records, got %d", len(records))
	}
}

func TestListWithLimit(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create multiple test records with unique logins
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		login := uniqueLogin(fmt.Sprintf("user%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("User %d", i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test GET /api/v1/res.users?limit=2
	req := httptest.NewRequest("GET", "/api/v1/res.users?limit=2", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	records, ok := response["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' to be an array")
	}

	if len(records) > 2 {
		t.Errorf("Expected at most 2 records with limit=2, got %d", len(records))
	}
}

func TestListWithDomain(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test records with unique logins
	ctx := context.Background()
	login1 := uniqueLogin("john")
	login2 := uniqueLogin("jane")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "John Doe", login1, login1+"@test.com", true,
		"Jane Doe", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test GET /api/v1/res.users?name=John%20Doe (URL-encoded space)
	req := httptest.NewRequest("GET", "/api/v1/res.users?name=John%20Doe", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	records, ok := response["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' to be an array")
	}

	if len(records) == 0 {
		t.Error("Expected at least 1 record matching domain")
	}
}

func TestListInvalidModel(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test GET /api/v1/invalid.model
	req := httptest.NewRequest("GET", "/api/v1/invalid.model", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test POST /api/v1/res.users with unique login
	login := uniqueLogin("testuser")
	payload := map[string]interface{}{
		"name":     "Test User",
		"login":    login,
		"email":    login + "@example.com",
		"password": "testpass123",
		"active":   true,
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["model"] != "res.users" {
		t.Errorf("Expected model 'res.users', got '%v'", response["model"])
	}

	id, ok := response["id"].(float64)
	if !ok {
		t.Fatal("Expected 'id' in response")
	}

	if id <= 0 {
		t.Errorf("Expected positive ID, got %f", id)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	if record["name"] != "Test User" {
		t.Errorf("Expected name 'Test User', got '%v'", record["name"])
	}
}

func TestCreateInvalidJSON(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test POST with invalid JSON
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBufferString("invalid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestCreateInvalidModel(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	payload := map[string]interface{}{
		"name": "Test",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/invalid.model", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestRead(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test record with unique login
	ctx := context.Background()
	login := uniqueLogin("testuser")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Test User", login, login+"@example.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test GET /api/v1/res.users/:id
	req := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	if record["name"] != "Test User" {
		t.Errorf("Expected name 'Test User', got '%v'", record["name"])
	}
}

func TestReadInvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test GET /api/v1/res.users/invalid
	req := httptest.NewRequest("GET", "/api/v1/res.users/invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestReadNonExistent(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test GET /api/v1/res.users/999999
	req := httptest.NewRequest("GET", "/api/v1/res.users/999999", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 200 with empty record or 404
	// Implementation may vary
	if w.Code != http.StatusOK && w.Code != http.StatusNotFound {
		t.Errorf("Expected status 200 or 404, got %d", w.Code)
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test record with unique login
	ctx := context.Background()
	login := uniqueLogin("original")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Original Name", login, login+"@example.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test PUT /api/v1/res.users/:id
	payload := map[string]interface{}{
		"name":  "Updated Name",
		"email": "updated@example.com",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("PUT", "/api/v1/res.users/"+strconv.FormatInt(id, 10), bytes.NewBuffer(body))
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

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	if record["name"] != "Updated Name" {
		t.Errorf("Expected name 'Updated Name', got '%v'", record["name"])
	}
}

func TestUpdateInvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	payload := map[string]interface{}{
		"name": "Updated Name",
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("PUT", "/api/v1/res.users/invalid", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test record with unique login
	ctx := context.Background()
	login := uniqueLogin("todelete")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "To Delete", login, login+"@example.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test DELETE /api/v1/res.users/:id
	req := httptest.NewRequest("DELETE", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["message"] == nil {
		t.Error("Expected 'message' in response")
	}

	// Verify record was deleted
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = $1", id).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check if record exists: %v", err)
	}

	if count != 0 {
		t.Error("Record should have been deleted")
	}
}

func TestDeleteInvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test DELETE /api/v1/res.users/invalid
	req := httptest.NewRequest("DELETE", "/api/v1/res.users/invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestSearchRead(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Create test records with unique logins
	ctx := context.Background()
	login1 := uniqueLogin("user1")
	login2 := uniqueLogin("user2")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "User 1", login1, login1+"@test.com", true,
		"User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test POST /api/v1/res.users/search_read
	payload := map[string]interface{}{
		"domain": []interface{}{},
		"fields": []string{"name", "login"},
		"limit":  10,
		"offset": 0,
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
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

	records, ok := response["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' to be an array")
	}

	if len(records) < 2 {
		t.Errorf("Expected at least 2 records, got %d", len(records))
	}
}

func TestInfo(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Both spellings are registered by SetupRoutes; the served body is the API
	// contract, so assert its status and fields through the router.
	for _, path := range []string{"/api/v1", "/api/v1/"} {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200: %s", path, w.Code, w.Body.String())
		}

		var response struct {
			Message   string            `json:"message"`
			Version   string            `json:"version"`
			Endpoints map[string]string `json:"endpoints"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("GET %s: failed to parse response: %v", path, err)
		}
		if response.Message != "godo API" {
			t.Errorf("GET %s: message = %q, want %q", path, response.Message, "godo API")
		}
		if response.Version != "1.0.0" {
			t.Errorf("GET %s: version = %q, want %q", path, response.Version, "1.0.0")
		}
		if got := response.Endpoints["api_base"]; got != "/api/v1" {
			t.Errorf("GET %s: endpoints.api_base = %q, want %q", path, got, "/api/v1")
		}
		for _, key := range []string{"health", "model_list", "model_read", "model_create", "model_update", "model_delete", "search_read", "call_method", "jsonrpc"} {
			if _, ok := response.Endpoints[key]; !ok {
				t.Errorf("GET %s: endpoints missing %q", path, key)
			}
		}
	}
}

func TestFormatCSVValue(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name     string
		input    interface{}
		expected string
	}{
		// Nil value
		{"nil", nil, ""},

		// String types
		{"simple string", "hello", "hello"},
		{"string with comma", "hello,world", `"hello,world"`},
		{"string with quote", `hello"world`, `"hello""world"`},
		{"string with newline", "hello\nworld", "\"hello\nworld\""},
		{"empty string", "", ""},

		// Boolean types
		{"bool true", true, "True"},
		{"bool false", false, "False"},

		// Integer types
		{"int", 42, "42"},
		{"int8", int8(8), "8"},
		{"int16", int16(16), "16"},
		{"int32", int32(32), "32"},
		{"int64", int64(64), "64"},
		{"negative int", -5, "-5"},

		// Unsigned types
		{"uint", uint(100), "100"},
		{"uint8", uint8(8), "8"},
		{"uint16", uint16(16), "16"},
		{"uint32", uint32(32), "32"},
		{"uint64", uint64(64), "64"},

		// Float types
		{"float32", float32(3.14), "3.14"},
		{"float64", float64(2.718), "2.718"},
		{"float whole", float64(10.0), "10"},

		// Time
		{"time", time.Date(2024, 1, 15, 10, 30, 45, 0, time.UTC), "2024-01-15 10:30:45"},

		// Other types
		{"slice", []int{1, 2, 3}, "[1 2 3]"},
		{"map", map[string]int{"a": 1}, "map[a:1]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := router.formatCSVValue(tt.input)
			if result != tt.expected {
				t.Errorf("formatCSVValue(%v) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestGenerateCSV(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Test with simple records
	records := []map[string]interface{}{
		{"id": 1, "name": "User 1", "email": "user1@test.com"},
		{"id": 2, "name": "User 2", "email": "user2@test.com"},
	}
	fields := []string{"id", "name", "email"}

	csvBytes, err := router.generateCSV(records, fields)
	if err != nil {
		t.Fatalf("generateCSV failed: %v", err)
	}

	csvStr := string(csvBytes)

	// Check header row
	if !strings.Contains(csvStr, "id,name,email") {
		t.Error("CSV should contain header row")
	}

	// Check data rows
	if !strings.Contains(csvStr, "User 1") {
		t.Error("CSV should contain User 1")
	}
	if !strings.Contains(csvStr, "User 2") {
		t.Error("CSV should contain User 2")
	}
}

func TestGenerateCSV_Empty(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	records := []map[string]interface{}{}
	fields := []string{"id", "name"}

	csvBytes, err := router.generateCSV(records, fields)
	if err != nil {
		t.Fatalf("generateCSV failed: %v", err)
	}

	// For empty records, the function returns empty byte array (no header)
	if len(csvBytes) != 0 {
		t.Errorf("Expected empty CSV for no records, got %d bytes", len(csvBytes))
	}
}

func TestGenerateCSV_SpecialChars(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	records := []map[string]interface{}{
		{"id": 1, "name": "User, With Comma", "email": "test@test.com"},
		{"id": 2, "name": "User \"Quote\"", "email": "quote@test.com"},
	}
	fields := []string{"id", "name", "email"}

	csvBytes, err := router.generateCSV(records, fields)
	if err != nil {
		t.Fatalf("generateCSV failed: %v", err)
	}

	// The CSV should properly escape the special characters
	csvStr := string(csvBytes)
	if csvStr == "" {
		t.Error("CSV should not be empty")
	}
}

func TestConvertCSVValue(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name      string
		value     string
		fieldType string
		expected  interface{}
		wantErr   bool
	}{
		// Integer types
		{"integer valid", "42", "integer", int64(42), false},
		{"integer empty", "", "integer", nil, false},
		{"integer invalid", "abc", "integer", nil, true},
		{"many2one valid", "10", "many2one", int64(10), false},
		{"many2one empty", "", "many2one", nil, false},

		// Float types
		{"float valid", "3.14", "float", float64(3.14), false},
		{"float empty", "", "float", nil, false},
		{"float invalid", "xyz", "float", nil, true},
		{"monetary valid", "99.99", "monetary", float64(99.99), false},
		{"monetary empty", "", "monetary", nil, false},

		// Boolean
		{"boolean true", "true", "boolean", true, false},
		{"boolean True", "True", "boolean", true, false},
		{"boolean 1", "1", "boolean", true, false},
		{"boolean yes", "yes", "boolean", true, false},
		{"boolean false", "false", "boolean", false, false},
		{"boolean 0", "0", "boolean", false, false},
		{"boolean no", "no", "boolean", false, false},

		// Date
		{"date ISO", "2026-01-15", "date", "2026-01-15", false},
		{"date US", "01/15/2026", "date", "2026-01-15", false},
		{"date empty", "", "date", nil, false},
		{"date unknown format", "15-Jan-2026", "date", "15-Jan-2026", false},

		// Datetime
		{"datetime standard", "2026-01-15 10:30:00", "datetime", "2026-01-15 10:30:00", false},
		{"datetime T format", "2026-01-15T10:30:00", "datetime", "2026-01-15 10:30:00", false},
		{"datetime Z format", "2026-01-15T10:30:00Z", "datetime", "2026-01-15 10:30:00", false},
		{"datetime empty", "", "datetime", nil, false},
		{"datetime unknown", "Jan 15 2026", "datetime", "Jan 15 2026", false},

		// Selection
		{"selection", "draft", "selection", "draft", false},

		// Default (char, text, html)
		{"char", "hello", "char", "hello", false},
		{"text", "long text", "text", "long text", false},
		{"html", "<p>hi</p>", "html", "<p>hi</p>", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := router.convertCSVValue(tt.value, tt.fieldType)
			if (err != nil) != tt.wantErr {
				t.Errorf("convertCSVValue(%q, %q) error = %v, wantErr %v", tt.value, tt.fieldType, err, tt.wantErr)
				return
			}
			if !tt.wantErr && result != tt.expected {
				t.Errorf("convertCSVValue(%q, %q) = %v (%T), want %v (%T)", tt.value, tt.fieldType, result, result, tt.expected, tt.expected)
			}
		})
	}
}

func TestGenerateCSV_NoRequestedFields(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	records := []map[string]interface{}{
		{"name": "Alice", "age": 30},
	}

	// When no fields specified, should use all fields from first record
	csvBytes, err := router.generateCSV(records, nil)
	if err != nil {
		t.Fatalf("generateCSV failed: %v", err)
	}

	csvStr := string(csvBytes)
	if !strings.Contains(csvStr, "Alice") {
		t.Error("CSV should contain record data when no fields specified")
	}
}

func TestExportCSV_InvalidModel(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/nonexistent.model/export", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}
}

func TestCallMethod_InvalidModel(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	body := `{"ids": [1], "args": []}`
	req := httptest.NewRequest("POST", "/api/v1/nonexistent.model/call/some_method", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}
}
