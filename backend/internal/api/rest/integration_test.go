package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// integrationTestCounter provides unique identifiers for test isolation
var integrationTestCounter int64

// uniqueIntegrationLogin generates a unique login for test isolation
func uniqueIntegrationLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&integrationTestCounter, 1))
}

// TestFullCRUDWorkflow tests a complete CRUD workflow
func TestFullCRUDWorkflow(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Step 1: Create a record with unique login
	login := uniqueIntegrationLogin("integration_test")
	createPayload := map[string]interface{}{
		"name":     "Integration Test User",
		"login":    login,
		"email":    login + "@test.com",
		"password": "testpass123",
		"active":   true,
	}

	createBody, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	router.engine.ServeHTTP(createW, createReq)

	if createW.Code != http.StatusCreated {
		t.Fatalf("Create failed with status %d: %s", createW.Code, createW.Body.String())
	}

	var createResponse map[string]interface{}
	if err := json.Unmarshal(createW.Body.Bytes(), &createResponse); err != nil {
		t.Fatalf("Failed to parse create response: %v", err)
	}

	createdID, ok := createResponse["id"].(float64)
	if !ok {
		t.Fatal("Expected 'id' in create response")
	}
	id := int64(createdID)

	// Step 2: Read the created record
	readReq := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	readW := httptest.NewRecorder()
	router.engine.ServeHTTP(readW, readReq)

	if readW.Code != http.StatusOK {
		t.Fatalf("Read failed with status %d: %s", readW.Code, readW.Body.String())
	}

	var readResponse map[string]interface{}
	if err := json.Unmarshal(readW.Body.Bytes(), &readResponse); err != nil {
		t.Fatalf("Failed to parse read response: %v", err)
	}

	record, ok := readResponse["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in read response")
	}

	if record["name"] != "Integration Test User" {
		t.Errorf("Expected name 'Integration Test User', got '%v'", record["name"])
	}

	// Step 3: Update the record
	updatePayload := map[string]interface{}{
		"name":  "Updated Integration Test User",
		"email": "updated@test.com",
	}

	updateBody, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest("PUT", "/api/v1/res.users/"+strconv.FormatInt(id, 10), bytes.NewBuffer(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateW := httptest.NewRecorder()
	router.engine.ServeHTTP(updateW, updateReq)

	if updateW.Code != http.StatusOK {
		t.Fatalf("Update failed with status %d: %s", updateW.Code, updateW.Body.String())
	}

	// Step 4: Verify the update
	readReq2 := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	readW2 := httptest.NewRecorder()
	router.engine.ServeHTTP(readW2, readReq2)

	var readResponse2 map[string]interface{}
	json.Unmarshal(readW2.Body.Bytes(), &readResponse2)
	record2 := readResponse2["record"].(map[string]interface{})

	if record2["name"] != "Updated Integration Test User" {
		t.Errorf("Expected updated name 'Updated Integration Test User', got '%v'", record2["name"])
	}

	// Step 5: Delete the record
	deleteReq := httptest.NewRequest("DELETE", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	deleteW := httptest.NewRecorder()
	router.engine.ServeHTTP(deleteW, deleteReq)

	if deleteW.Code != http.StatusOK {
		t.Fatalf("Delete failed with status %d: %s", deleteW.Code, deleteW.Body.String())
	}

	// Step 6: Verify deletion
	readReq3 := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
	readW3 := httptest.NewRecorder()
	router.engine.ServeHTTP(readW3, readReq3)

	// Should return 404 or empty result
	if readW3.Code == http.StatusOK {
		var readResponse3 map[string]interface{}
		json.Unmarshal(readW3.Body.Bytes(), &readResponse3)
		record3 := readResponse3["record"]
		if record3 != nil {
			t.Error("Record should be deleted but still exists")
		}
	}
}

// TestSearchReadWorkflow tests search and read workflow
func TestSearchReadWorkflow(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()

	// Create multiple test records with unique logins
	for i := 0; i < 3; i++ {
		login := uniqueIntegrationLogin(fmt.Sprintf("searchuser%d", i))
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Search User "+strconv.Itoa(i), login, login+"@test.com", true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Search for records
	searchPayload := map[string]interface{}{
		"domain": [][]interface{}{
			{"name", "ilike", "%Search User%"},
		},
		"fields": []string{"id", "name", "email"},
		"limit":  10,
		"offset": 0,
	}

	searchBody, _ := json.Marshal(searchPayload)
	searchReq := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(searchBody))
	searchReq.Header.Set("Content-Type", "application/json")
	searchW := httptest.NewRecorder()
	router.engine.ServeHTTP(searchW, searchReq)

	if searchW.Code != http.StatusOK {
		t.Fatalf("SearchRead failed with status %d: %s", searchW.Code, searchW.Body.String())
	}

	var searchResponse map[string]interface{}
	if err := json.Unmarshal(searchW.Body.Bytes(), &searchResponse); err != nil {
		t.Fatalf("Failed to parse search response: %v", err)
	}

	records, ok := searchResponse["records"].([]interface{})
	if !ok {
		t.Fatal("Expected 'records' in search response")
	}

	if len(records) < 3 {
		t.Errorf("Expected at least 3 records, got %d", len(records))
	}
}

// TestBatchOperationsWorkflow tests batch create and update operations
func TestBatchOperationsWorkflow(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple records in sequence with unique logins
	var createdIDs []int64
	for i := 0; i < 3; i++ {
		login := uniqueIntegrationLogin(fmt.Sprintf("batchuser%d", i))
		createPayload := map[string]interface{}{
			"name":     "Batch User " + strconv.Itoa(i),
			"login":    login,
			"email":    login + "@test.com",
			"password": "testpass123",
			"active":   true,
		}

		createBody, _ := json.Marshal(createPayload)
		createReq := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(createBody))
		createReq.Header.Set("Content-Type", "application/json")
		createW := httptest.NewRecorder()
		router.engine.ServeHTTP(createW, createReq)

		if createW.Code != http.StatusCreated {
			t.Fatalf("Batch create failed for user %d with status %d", i, createW.Code)
		}

		var createResponse map[string]interface{}
		json.Unmarshal(createW.Body.Bytes(), &createResponse)
		id := int64(createResponse["id"].(float64))
		createdIDs = append(createdIDs, id)
	}

	// Verify all records were created
	if len(createdIDs) != 3 {
		t.Errorf("Expected 3 created IDs, got %d", len(createdIDs))
	}

	// Update all records
	for _, id := range createdIDs {
		updatePayload := map[string]interface{}{
			"active": false,
		}

		updateBody, _ := json.Marshal(updatePayload)
		updateReq := httptest.NewRequest("PUT", "/api/v1/res.users/"+strconv.FormatInt(id, 10), bytes.NewBuffer(updateBody))
		updateReq.Header.Set("Content-Type", "application/json")
		updateW := httptest.NewRecorder()
		router.engine.ServeHTTP(updateW, updateReq)

		if updateW.Code != http.StatusOK {
			t.Fatalf("Batch update failed for ID %d with status %d", id, updateW.Code)
		}
	}

	// Verify all records were updated
	for _, id := range createdIDs {
		readReq := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
		readW := httptest.NewRecorder()
		router.engine.ServeHTTP(readW, readReq)

		var readResponse map[string]interface{}
		json.Unmarshal(readW.Body.Bytes(), &readResponse)
		record := readResponse["record"].(map[string]interface{})

		if record["active"] != false {
			t.Errorf("Record %d should be inactive after update", id)
		}
	}
}

// TestErrorHandlingWorkflow tests error handling in workflows
func TestErrorHandlingWorkflow(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Test 1: Create with invalid data
	invalidPayload := map[string]interface{}{
		"name": "", // Empty required field
	}

	invalidBody, _ := json.Marshal(invalidPayload)
	invalidReq := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(invalidBody))
	invalidReq.Header.Set("Content-Type", "application/json")
	invalidW := httptest.NewRecorder()
	router.engine.ServeHTTP(invalidW, invalidReq)

	// Should return error status
	if invalidW.Code == http.StatusCreated {
		t.Error("Expected error for invalid data, got success")
	}

	// Test 2: Read non-existent record
	readReq := httptest.NewRequest("GET", "/api/v1/res.users/999999", nil)
	readW := httptest.NewRecorder()
	router.engine.ServeHTTP(readW, readReq)

	// Should return 404 or empty result
	if readW.Code == http.StatusOK {
		var readResponse map[string]interface{}
		json.Unmarshal(readW.Body.Bytes(), &readResponse)
		record := readResponse["record"]
		if record != nil {
			t.Error("Expected empty result for non-existent record")
		}
	}

	// Test 3: Update non-existent record
	updatePayload := map[string]interface{}{
		"name": "Test",
	}

	updateBody, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest("PUT", "/api/v1/res.users/999999", bytes.NewBuffer(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateW := httptest.NewRecorder()
	router.engine.ServeHTTP(updateW, updateReq)

	// Should return error status
	if updateW.Code == http.StatusOK {
		t.Error("Expected error for updating non-existent record, got success")
	}
}

