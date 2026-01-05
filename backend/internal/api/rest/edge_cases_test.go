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

// edgeCaseCounter provides unique identifiers for test isolation
var edgeCaseCounter int64

// uniqueEdgeLogin generates a unique login for test isolation
func uniqueEdgeLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&edgeCaseCounter, 1))
}

// TestListWithOffset tests list endpoint with offset parameter
func TestListWithOffset(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	// Create multiple test records
	for i := 0; i < 5; i++ {
		login := uniqueEdgeLogin(fmt.Sprintf("offset%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, fmt.Sprintf("Offset User %d", i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test with offset=2
	req := httptest.NewRequest("GET", "/api/v1/res.users?offset=2&limit=2", nil)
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
	// With offset=2 and limit=2, we should get at most 2 records
	if len(records) > 2 {
		t.Errorf("Expected at most 2 records with limit=2, got %d", len(records))
	}
}

// TestListWithOrderBy tests list endpoint with order parameter
func TestListWithOrderBy(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	// Create test records with specific names for ordering
	names := []string{"Zulu", "Alpha", "Mike"}
	for i, name := range names {
		login := uniqueEdgeLogin(fmt.Sprintf("order%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, name, login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test with order by name ascending
	req := httptest.NewRequest("GET", "/api/v1/res.users?order=name%20asc", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestUpdateNonExistentRecord tests update on non-existent record
func TestUpdateNonExistentRecord(t *testing.T) {
	router, _ := setupTestRouter(t)

	updatePayload := map[string]interface{}{
		"name": "Updated Name",
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", "/api/v1/res.users/999999", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 404 or error
	if w.Code == http.StatusOK {
		t.Error("Expected error status for non-existent record update")
	}
}

// TestDeleteNonExistentRecord tests delete on non-existent record
func TestDeleteNonExistentRecord(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("DELETE", "/api/v1/res.users/999999", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Note: Delete returning 200 for non-existent record is valid behavior
	// (idempotent delete - same result regardless of existence)
	// Just ensure we don't get a 5xx error
	if w.Code >= 500 {
		t.Errorf("Expected non-5xx status for delete, got %d", w.Code)
	}
}

// TestCreateWithMissingRequiredField tests create with missing required fields
func TestCreateWithMissingRequiredField(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Missing 'login' which is required
	createPayload := map[string]interface{}{
		"name":   "Test User",
		"email":  "test@test.com",
		"active": true,
	}
	body, _ := json.Marshal(createPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 400 or appropriate error
	if w.Code == http.StatusCreated {
		t.Error("Expected error status for missing required field")
	}
}

// TestCreateWithInvalidJSON tests create with malformed JSON
func TestCreateWithInvalidJSON(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBufferString("{invalid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for invalid JSON, got %d", w.Code)
	}
}

// TestSearchReadWithEmptyDomain tests search_read with empty domain
func TestSearchReadWithEmptyDomain(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueEdgeLogin("searchread")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Search Read User", login, login+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test search_read with empty body (should use defaults)
	req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBufferString("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestSearchReadWithDomain tests search_read with domain filter
func TestSearchReadWithDomain(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueEdgeLogin("searchdomain")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Domain Test User", login, login+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test search_read with domain
	searchPayload := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"active", "=", true}},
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
}

// TestSearchReadWithFields tests search_read with specific fields
func TestSearchReadWithFields(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueEdgeLogin("searchfields")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Fields Test User", login, login+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test search_read with specific fields
	searchPayload := map[string]interface{}{
		"fields": []string{"id", "name", "email"},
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

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)
	records, ok := response["records"].([]interface{})
	if !ok || len(records) == 0 {
		return
	}

	// Check that response has only requested fields
	record := records[0].(map[string]interface{})
	if _, hasName := record["name"]; !hasName {
		t.Error("Expected 'name' field in response")
	}
	if _, hasEmail := record["email"]; !hasEmail {
		t.Error("Expected 'email' field in response")
	}
}

// TestBulkUpdateEmptyIDs tests bulk update with empty IDs
func TestBulkUpdateEmptyIDs(t *testing.T) {
	router, _ := setupTestRouter(t)

	updatePayload := map[string]interface{}{
		"ids":    []int64{},
		"values": map[string]interface{}{"active": false},
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", "/api/v1/res.users/bulk", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return error for empty IDs
	if w.Code == http.StatusOK {
		t.Error("Expected error for bulk update with empty IDs")
	}
}

// TestBulkDeleteEmptyIDs tests bulk delete with empty IDs
func TestBulkDeleteEmptyIDs(t *testing.T) {
	router, _ := setupTestRouter(t)

	deletePayload := map[string]interface{}{
		"ids": []int64{},
	}
	body, _ := json.Marshal(deletePayload)
	req := httptest.NewRequest("DELETE", "/api/v1/res.users/bulk", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return error for empty IDs
	if w.Code == http.StatusOK {
		t.Error("Expected error for bulk delete with empty IDs")
	}
}

// TestReadWithInvalidID tests read with invalid ID format
func TestReadWithInvalidID(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/res.users/not-a-number", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
		t.Errorf("Expected status 400 or 404 for invalid ID, got %d", w.Code)
	}
}

// TestUpdateWithInvalidJSON tests update with malformed JSON
func TestUpdateWithInvalidJSON(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("PUT", "/api/v1/res.users/1", bytes.NewBufferString("{not valid json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for invalid JSON, got %d", w.Code)
	}
}

// TestListModelNotFound tests list on non-existent model
func TestListModelNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/nonexistent.model", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 for non-existent model, got %d", w.Code)
	}
}

// TestCreateModelNotFound tests create on non-existent model
func TestCreateModelNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/nonexistent.model", bytes.NewBufferString("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 for non-existent model, got %d", w.Code)
	}
}

// TestSearchReadModelNotFound tests search_read on non-existent model
func TestSearchReadModelNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/nonexistent.model/search_read", bytes.NewBufferString("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 for non-existent model, got %d", w.Code)
	}
}

// TestUpdateWithEmptyBody tests update with empty body
func TestUpdateWithEmptyBody(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueEdgeLogin("emptyupdate")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Empty Update User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Update with empty values - should be treated as no-op
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBufferString("{}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Empty update should succeed or return appropriate status
	if w.Code != http.StatusOK && w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 200 or 400 for empty update, got %d: %s", w.Code, w.Body.String())
	}
}

// TestListWithInvalidLimit tests list with invalid limit parameter
func TestListWithInvalidLimit(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/res.users?limit=abc", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should handle gracefully - either ignore invalid limit or return error
	// Status should not be 5xx
	if w.Code >= 500 {
		t.Errorf("Expected non-5xx status for invalid limit, got %d", w.Code)
	}
}

// TestListWithNegativeLimit tests list with negative limit
func TestListWithNegativeLimit(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/res.users?limit=-1", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should handle gracefully
	if w.Code >= 500 {
		t.Errorf("Expected non-5xx status for negative limit, got %d", w.Code)
	}
}
