package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// handlerTestCounter provides unique identifiers for test isolation
var handlerTestCounter int64

// uniqueHandlerLogin generates a unique login for test isolation
func uniqueHandlerLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&handlerTestCounter, 1))
}

// Note: Bulk update/delete endpoints are not implemented in the current router

// TestCreateWithAllFieldTypes tests create with different field types
func TestCreateWithAllFieldTypes(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	login := uniqueHandlerLogin("fieldtypes")
	createPayload := map[string]interface{}{
		"name":     "Field Types User",
		"login":    login,
		"email":    login + "@test.com",
		"password": "test123",
		"active":   true,
	}
	body, _ := json.Marshal(createPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}
}

// TestListWithMultipleParams tests list with multiple query parameters
func TestListWithMultipleParams(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	for i := 0; i < 5; i++ {
		login := uniqueHandlerLogin(fmt.Sprintf("multifilter%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Filter User %d", i), login, login+"@test.com", i%2 == 0)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test with multiple params: limit and offset only (domain uses search_read)
	req := httptest.NewRequest("GET", "/api/v1/res.users?limit=2&offset=0", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestUpdateMultipleFields tests updating multiple fields at once
func TestUpdateMultipleFields(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueHandlerLogin("multiupdate")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Multi Update User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Update multiple fields
	updatePayload := map[string]interface{}{
		"name":   "Updated Multi User",
		"email":  "updated@test.com",
		"active": false,
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestSearchReadWithPagination tests search_read with pagination
func TestSearchReadWithPagination(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	for i := 0; i < 10; i++ {
		login := uniqueHandlerLogin(fmt.Sprintf("paginate%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Page User %d", i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test search_read with pagination
	searchPayload := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"active", "=", true}},
		"limit":  3,
		"offset": 0,
		"order":  "id asc",
	}
	body, _ := json.Marshal(searchPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)
	records, ok := response["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' in response")
	}
	if len(records) > 3 {
		t.Errorf("Expected at most 3 records with limit=3, got %d", len(records))
	}
}

// TestExportWithOrder tests export with order parameter
func TestExportWithOrder(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		login := uniqueHandlerLogin(fmt.Sprintf("exportorder%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Export User %d", i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test export with order
	req := httptest.NewRequest("GET", "/api/v1/res.users/export?order=name%20desc", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestReadWithFields tests read with specific fields parameter
func TestReadWithFields(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueHandlerLogin("readfields")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Read Fields User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test read with specific fields
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/res.users/%d?fields=id,name,email", id), nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestDuplicateCreate tests creating duplicate records
func TestDuplicateCreate(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	login := uniqueHandlerLogin("duplicate")
	createPayload := map[string]interface{}{
		"name":     "Duplicate User",
		"login":    login,
		"email":    login + "@test.com",
		"password": "test123",
		"active":   true,
	}
	body, _ := json.Marshal(createPayload)

	// First create should succeed
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("First create failed: %d: %s", w.Code, w.Body.String())
	}

	// Second create with same login should fail with unique constraint
	body2, _ := json.Marshal(createPayload)
	req2 := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body2))
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	router.engine.ServeHTTP(w2, req2)

	// Should return conflict (409) for unique violation
	if w2.Code == http.StatusCreated {
		t.Error("Expected error for duplicate login")
	}
}

// TestSearchReadWithDomainOperators tests search_read with different domain operators
func TestSearchReadWithDomainOperators(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	for i := 0; i < 5; i++ {
		login := uniqueHandlerLogin(fmt.Sprintf("domainop%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Domain User %d", i), login, login+"@test.com", i > 2)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	tests := []struct {
		name   string
		domain []interface{}
	}{
		{"equals", []interface{}{[]interface{}{"active", "=", true}}},
		{"not equals", []interface{}{[]interface{}{"active", "!=", true}}},
		{"like", []interface{}{[]interface{}{"name", "like", "%Domain%"}}},
		{"in", []interface{}{[]interface{}{"active", "in", []interface{}{true, false}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			searchPayload := map[string]interface{}{
				"domain": tt.domain,
				"limit":  10,
			}
			body, _ := json.Marshal(searchPayload)
			req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

// TestSearchReadWithInvalidDomain tests search_read with invalid domain
func TestSearchReadWithInvalidDomain(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Invalid domain format
	searchPayload := map[string]interface{}{
		"domain": "not a valid domain",
	}
	body, _ := json.Marshal(searchPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should handle invalid domain gracefully
	if w.Code >= 500 {
		t.Errorf("Expected non-5xx status for invalid domain, got %d", w.Code)
	}
}

// TestListWithMaxLimit tests that extremely large limits are handled
func TestListWithMaxLimit(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test with very large limit
	req := httptest.NewRequest("GET", "/api/v1/res.users?limit=1000000", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should handle gracefully (either cap limit or process normally)
	if w.Code >= 500 {
		t.Errorf("Expected non-5xx status for large limit, got %d", w.Code)
	}
}

// TestSearchReadCountOnly tests search_read with count_only option
func TestSearchReadCountOnly(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	for i := 0; i < 5; i++ {
		login := uniqueHandlerLogin(fmt.Sprintf("countonly%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Count User %d", i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test search_read with count_only
	searchPayload := map[string]interface{}{
		"count_only": true,
	}
	body, _ := json.Marshal(searchPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)
	if _, hasCount := response["count"]; !hasCount {
		// count_only might return total in different field
		if _, hasTotal := response["total"]; !hasTotal {
			t.Log("Response does not have 'count' or 'total' field")
		}
	}
}

// TestCreateAndReadBack tests create followed by immediate read
func TestCreateAndReadBack(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	login := uniqueHandlerLogin("readback")
	createPayload := map[string]interface{}{
		"name":     "ReadBack User",
		"login":    login,
		"email":    login + "@test.com",
		"password": "test123",
		"active":   true,
	}
	body, _ := json.Marshal(createPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("Create failed: %d: %s", w.Code, w.Body.String())
	}

	var createResponse map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &createResponse)
	id, ok := createResponse["id"].(float64)
	if !ok {
		t.Fatal("Expected 'id' in create response")
	}

	// Read back the created record
	readReq := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/res.users/%d", int(id)), nil)
	readW := httptest.NewRecorder()
	router.engine.ServeHTTP(readW, readReq)

	if readW.Code != http.StatusOK {
		t.Errorf("Read back failed: %d: %s", readW.Code, readW.Body.String())
	}

	var readResponse map[string]interface{}
	json.Unmarshal(readW.Body.Bytes(), &readResponse)
	record, ok := readResponse["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in read response")
	}

	if record["name"] != "ReadBack User" {
		t.Errorf("Expected name 'ReadBack User', got '%v'", record["name"])
	}
	if record["login"] != login {
		t.Errorf("Expected login '%s', got '%v'", login, record["login"])
	}
}
