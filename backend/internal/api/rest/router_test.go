package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"godo/internal/db"
	"godo/internal/orm/registry"
	"godo/internal/testutil"
)

func setupTestRouter(t *testing.T) (*Router, *db.Pool) {
	pool := testutil.SetupTestDB(t)
	reg := registry.GetRegistry()
	
	// Register a test model using NewModel
	userFields := map[string]*registry.Field{
		"id":     registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":   registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login":  registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email":  registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"active": registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
	}
	
	err := reg.Register(registry.NewModel("res.users", "res_users", "Users", "", userFields))
	if err != nil {
		t.Fatalf("Failed to register model: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()

	return router, pool
}

func TestList(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test records
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "User 1", "user1", "user1@test.com", true,
		"User 2", "user2", "user2@test.com", true)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple test records
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("User %d", i), fmt.Sprintf("user%d", i), fmt.Sprintf("user%d@test.com", i), true)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test records
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "John Doe", "john", "john@test.com", true,
		"Jane Doe", "jane", "jane@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test GET /api/v1/res.users?name=John Doe
	req := httptest.NewRequest("GET", "/api/v1/res.users?name=John Doe", nil)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test POST /api/v1/res.users
	payload := map[string]interface{}{
		"name":  "Test User",
		"login": "testuser",
		"email": "test@example.com",
		"active": true,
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test record
	ctx := context.Background()
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Test User", "testuser", "test@example.com", true).Scan(&id)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test record
	ctx := context.Background()
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Original Name", "original", "original@example.com", true).Scan(&id)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test record
	ctx := context.Background()
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "To Delete", "todelete", "delete@example.com", true).Scan(&id)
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
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test records
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "User 1", "user1", "user1@test.com", true,
		"User 2", "user2", "user2@test.com", true)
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
	router, _ := setupTestRouter(t)

	// Test GET /api/v1
	req := httptest.NewRequest("GET", "/api/v1", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["message"] == nil {
		t.Error("Expected 'message' in response")
	}

	if response["version"] == nil {
		t.Error("Expected 'version' in response")
	}
}
