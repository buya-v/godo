package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var modelsTestCounter int64

func uniqueModelTestSuffix(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&modelsTestCounter, 1))
}

func TestFormatModelName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple model", "res.partner", "Partner"},
		{"dotted model", "product.product", "Product"},
		{"three parts", "sale.order.line", "Line"},
		{"single part", "partner", "Partner"},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatModelName(tt.input)
			if result != tt.expected {
				t.Errorf("formatModelName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestSplitString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		delim    byte
		expected int
	}{
		{"dot separated", "res.partner", '.', 2},
		{"triple dot", "sale.order.line", '.', 3},
		{"no delimiter", "partner", '.', 1},
		{"empty string", "", '.', 1},
		{"comma separated", "a,b,c", ',', 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitString(tt.input, tt.delim)
			if len(result) != tt.expected {
				t.Errorf("splitString(%q, %q) returned %d parts, want %d", tt.input, string(tt.delim), len(result), tt.expected)
			}
		})
	}
}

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

// TestAPI_CreatePayloadValidation_InvalidFieldsRejected tests that invalid fields and malformed payloads in create requests are rejected
func TestAPI_CreatePayloadValidation_InvalidFieldsRejected(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name         string
		model        string
		payload      interface{}
		rawBody      string
		expectedCode int
		errSubstring string
	}{
		{
			name:         "string for integer field rejected",
			model:        "ir.favorite",
			payload:      map[string]interface{}{"res_model": "res.partner", "res_id": "not_a_number", "user_id": 1},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field res_id",
		},
		{
			name:         "decimal float for integer field rejected",
			model:        "ir.favorite",
			payload:      map[string]interface{}{"res_model": "res.partner", "res_id": 12.34, "user_id": 1},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field res_id",
		},
		{
			name:         "invalid string for boolean field rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": "Partner With Bad Bool", "active": "invalid_boolean_string"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field active",
		},
		{
			name:         "array for boolean field rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": "Partner Bad Bool Type", "active": []interface{}{true, false}},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field active",
		},
		{
			name:         "integer for char field rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": 12345, "email": "test@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name",
		},
		{
			name:         "boolean for char field rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": true, "email": "test@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name",
		},
		{
			name:         "object for char field rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": map[string]interface{}{"first": "John"}, "email": "test@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name",
		},
		{
			name:         "missing required password for res.users rejected",
			model:        "res.users",
			payload:      map[string]interface{}{"name": "User No Pwd", "login": uniqueModelTestSuffix("nopwd"), "email": "nopwd@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "password is required",
		},
		{
			name:         "empty required password for res.users rejected",
			model:        "res.users",
			payload:      map[string]interface{}{"name": "User Empty Pwd", "login": uniqueModelTestSuffix("emptypwd"), "password": ""},
			expectedCode: http.StatusBadRequest,
			errSubstring: "password is required",
		},
		{
			name:         "non-string password for res.users rejected",
			model:        "res.users",
			payload:      map[string]interface{}{"name": "User Int Pwd", "login": uniqueModelTestSuffix("intpwd"), "password": 123456},
			expectedCode: http.StatusBadRequest,
			errSubstring: "password must be a string",
		},
		{
			name:         "empty required name for res.partner rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": "", "email": "emptyname@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name is required",
		},
		{
			name:         "nil required name for res.partner rejected",
			model:        "res.partner",
			payload:      map[string]interface{}{"name": nil, "email": "nilname@test.com"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name is required",
		},
		{
			name:         "malformed JSON syntax rejected",
			model:        "res.partner",
			rawBody:      `{ "name": "Broken JSON", "email": }`,
			expectedCode: http.StatusBadRequest,
			errSubstring: "Invalid JSON",
		},
		{
			name:         "JSON array root rejected",
			model:        "res.partner",
			rawBody:      `[{"name": "Array Root"}]`,
			expectedCode: http.StatusBadRequest,
			errSubstring: "Invalid JSON",
		},
		{
			name:         "plain text body rejected",
			model:        "res.partner",
			rawBody:      `this is not json`,
			expectedCode: http.StatusBadRequest,
			errSubstring: "Invalid JSON",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Buffer
			if tt.rawBody != "" {
				bodyReader = bytes.NewBufferString(tt.rawBody)
			} else {
				jsonBytes, err := json.Marshal(tt.payload)
				if err != nil {
					t.Fatalf("Failed to marshal payload: %v", err)
				}
				bodyReader = bytes.NewBuffer(jsonBytes)
			}

			req := httptest.NewRequest("POST", "/api/v1/"+tt.model, bodyReader)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectedCode, w.Code, w.Body.String())
			}

			if tt.errSubstring != "" && !strings.Contains(w.Body.String(), tt.errSubstring) {
				t.Errorf("Expected error to contain %q, got %s", tt.errSubstring, w.Body.String())
			}
		})
	}
}

// TestAPI_UpdatePayloadValidation_InvalidFieldsRejected tests that invalid fields and malformed payloads in update requests are rejected
func TestAPI_UpdatePayloadValidation_InvalidFieldsRejected(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	// Create a test partner
	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test Partner For Update Validation", "updateval@test.com", true).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create test partner: %v", err)
	}

	// Create a test user
	var userID int64
	userLogin := uniqueModelTestSuffix("userupdval")
	err = pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Test User For Update Validation", userLogin, userLogin+"@test.com", true).Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	tests := []struct {
		name         string
		url          string
		payload      interface{}
		rawBody      string
		expectedCode int
		errSubstring string
	}{
		{
			name:         "invalid type for boolean field on update rejected",
			url:          fmt.Sprintf("/api/v1/res.partner/%d", partnerID),
			payload:      map[string]interface{}{"active": "not_a_boolean"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field active",
		},
		{
			name:         "invalid type for char field on update rejected",
			url:          fmt.Sprintf("/api/v1/res.partner/%d", partnerID),
			payload:      map[string]interface{}{"name": 98765},
			expectedCode: http.StatusBadRequest,
			errSubstring: "field name",
		},
		{
			name:         "invalid type for user password on update rejected",
			url:          fmt.Sprintf("/api/v1/res.users/%d", userID),
			payload:      map[string]interface{}{"password": 12345},
			expectedCode: http.StatusBadRequest,
			errSubstring: "password must be a string",
		},
		{
			name:         "malformed JSON in PUT rejected",
			url:          fmt.Sprintf("/api/v1/res.partner/%d", partnerID),
			rawBody:      `{ "name": "Unterminated string }`,
			expectedCode: http.StatusBadRequest,
			errSubstring: "Invalid JSON",
		},
		{
			name:         "invalid non-numeric ID parameter in PUT rejected",
			url:          "/api/v1/res.partner/not-a-number",
			payload:      map[string]interface{}{"name": "Updated Name"},
			expectedCode: http.StatusBadRequest,
			errSubstring: "Invalid ID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Buffer
			if tt.rawBody != "" {
				bodyReader = bytes.NewBufferString(tt.rawBody)
			} else {
				jsonBytes, err := json.Marshal(tt.payload)
				if err != nil {
					t.Fatalf("Failed to marshal payload: %v", err)
				}
				bodyReader = bytes.NewBuffer(jsonBytes)
			}

			req := httptest.NewRequest("PUT", tt.url, bodyReader)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectedCode, w.Code, w.Body.String())
			}

			if tt.errSubstring != "" && !strings.Contains(w.Body.String(), tt.errSubstring) {
				t.Errorf("Expected error to contain %q, got %s", tt.errSubstring, w.Body.String())
			}
		})
	}
}

// TestAPI_NonExistentModel_Rejected tests that operations on non-existent models are rejected with 404
func TestAPI_NonExistentModel_Rejected(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name         string
		method       string
		url          string
		body         string
		expectedCode int
	}{
		{
			name:         "GET list non-existent model",
			method:       "GET",
			url:          "/api/v1/non.existent.model",
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "POST create non-existent model",
			method:       "POST",
			url:          "/api/v1/non.existent.model",
			body:         `{"name": "test"}`,
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "GET read non-existent model",
			method:       "GET",
			url:          "/api/v1/non.existent.model/1",
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "PUT update non-existent model",
			method:       "PUT",
			url:          "/api/v1/non.existent.model/1",
			body:         `{"name": "updated"}`,
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "DELETE non-existent model",
			method:       "DELETE",
			url:          "/api/v1/non.existent.model/1",
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "POST search_read non-existent model",
			method:       "POST",
			url:          "/api/v1/non.existent.model/search_read",
			body:         `{}`,
			expectedCode: http.StatusNotFound,
		},
		{
			name:         "GET meta model info non-existent model",
			method:       "GET",
			url:          "/api/v1/meta/models/non.existent.model",
			expectedCode: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyReader *bytes.Buffer
			if tt.body != "" {
				bodyReader = bytes.NewBufferString(tt.body)
			} else {
				bodyReader = bytes.NewBuffer(nil)
			}

			req := httptest.NewRequest(tt.method, tt.url, bodyReader)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d. Body: %s", tt.expectedCode, w.Code, w.Body.String())
			}

			var response map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("Failed to parse JSON error response: %v", err)
			}
			if _, hasError := response["error"]; !hasError {
				t.Errorf("Expected 'error' field in response, got: %v", response)
			}
		})
	}
}

// TestAPI_InvalidIDParameters_Rejected tests that invalid ID path parameters are rejected with 400
func TestAPI_InvalidIDParameters_Rejected(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name   string
		method string
		url    string
	}{
		{
			name:   "GET read invalid alphanumeric ID",
			method: "GET",
			url:    "/api/v1/res.partner/abc123xyz",
		},
		{
			name:   "PUT update invalid ID format",
			method: "PUT",
			url:    "/api/v1/res.partner/invalid-id-format",
		},
		{
			name:   "DELETE invalid ID format",
			method: "DELETE",
			url:    "/api/v1/res.partner/non_numeric_id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.url, bytes.NewBufferString(`{}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusBadRequest {
				t.Errorf("Expected status 400 for invalid ID, got %d: %s", w.Code, w.Body.String())
			}

			var response map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("Failed to parse error response: %v", err)
			}
			if !strings.Contains(fmt.Sprintf("%v", response["error"]), "Invalid ID") {
				t.Errorf("Expected error to mention 'Invalid ID', got: %v", response["error"])
			}
		})
	}
}

// TestAPI_ResponsePayloadFiltering_GetModelInfo verifies JSON structure and omitempty filtering on metadata responses
func TestAPI_ResponsePayloadFiltering_GetModelInfo(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/meta/models/res.partner", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// Verify required model metadata fields are present
	if response["model"] != "res.partner" {
		t.Errorf("Expected model 'res.partner', got '%v'", response["model"])
	}
	if response["name"] != "Partner" && response["name"] != "Partners" {
		t.Errorf("Expected name 'Partner' or 'Partners', got '%v'", response["name"])
	}

	// Verify omitempty behavior: if description is empty, it should not be a non-empty garbage string
	if desc, exists := response["description"]; exists && desc == nil {
		t.Errorf("Description should not be nil if present: %v", desc)
	}
}

// TestAPI_ResponsePayloadFiltering_CreateAndRead verifies JSON response structure and sensitive field protection
func TestAPI_ResponsePayloadFiltering_CreateAndRead(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Step 1: Create a user record
	userLogin := uniqueModelTestSuffix("payloaduser")
	plainPassword := "SecretPassword123!"
	createPayload := map[string]interface{}{
		"name":     "Payload Verification User",
		"login":    userLogin,
		"email":    userLogin + "@payloadtest.com",
		"password": plainPassword,
		"active":   true,
	}

	createBytes, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(createBytes))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	router.engine.ServeHTTP(createW, createReq)

	if createW.Code != http.StatusCreated {
		t.Fatalf("Expected status 201 Created, got %d: %s", createW.Code, createW.Body.String())
	}

	var createResp map[string]interface{}
	if err := json.Unmarshal(createW.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("Failed to parse create response: %v", err)
	}

	// Verify top-level structure: model, id, record
	if createResp["model"] != "res.users" {
		t.Errorf("Expected model 'res.users', got '%v'", createResp["model"])
	}
	idFloat, ok := createResp["id"].(float64)
	if !ok || idFloat <= 0 {
		t.Fatalf("Expected valid positive numeric 'id', got: %v", createResp["id"])
	}
	userID := int64(idFloat)

	record, ok := createResp["record"].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected 'record' map in create response, got: %T", createResp["record"])
	}

	if record["name"] != "Payload Verification User" {
		t.Errorf("Expected record.name 'Payload Verification User', got '%v'", record["name"])
	}
	if record["login"] != userLogin {
		t.Errorf("Expected record.login '%s', got '%v'", userLogin, record["login"])
	}

	// Password security: password must NOT be plain text in response
	if passVal, ok := record["password"].(string); ok {
		if passVal == plainPassword {
			t.Errorf("Password must be hashed, but plaintext was returned in payload: %s", passVal)
		}
	}

	// Step 2: Read the user record
	readReq := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/res.users/%d", userID), nil)
	readW := httptest.NewRecorder()
	router.engine.ServeHTTP(readW, readReq)

	if readW.Code != http.StatusOK {
		t.Fatalf("Expected status 200 OK, got %d: %s", readW.Code, readW.Body.String())
	}

	// Verify ETag and Cache headers
	if readW.Header().Get("ETag") == "" {
		t.Error("Expected ETag header in read response")
	}
	if readW.Header().Get("Cache-Control") == "" {
		t.Error("Expected Cache-Control header in read response")
	}

	var readResp map[string]interface{}
	if err := json.Unmarshal(readW.Body.Bytes(), &readResp); err != nil {
		t.Fatalf("Failed to parse read response: %v", err)
	}

	if readResp["model"] != "res.users" {
		t.Errorf("Expected model 'res.users', got '%v'", readResp["model"])
	}
	if readRecord, ok := readResp["record"].(map[string]interface{}); ok {
		if readRecord["login"] != userLogin {
			t.Errorf("Expected login '%s', got '%v'", userLogin, readRecord["login"])
		}
	} else {
		t.Fatalf("Expected 'record' map in read response, got: %T", readResp["record"])
	}
}

// TestAPI_ResponsePayloadFiltering_UpdateReadonlyFieldsIgnored tests that readonly fields (id, create_date, write_date) are ignored in update payloads
func TestAPI_ResponsePayloadFiltering_UpdateReadonlyFieldsIgnored(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	var partnerID int64
	partnerName := uniqueModelTestSuffix("partner_readonly")
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ($1, $2, $3)
		RETURNING id
	`, partnerName, partnerName+"@test.com", true).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create partner: %v", err)
	}

	// Attempt to send readonly fields like id, create_date, write_date in update payload
	updatePayload := map[string]interface{}{
		"id":          int64(999999),
		"create_date": "1990-01-01T00:00:00Z",
		"write_date":  "1990-01-01T00:00:00Z",
		"name":        partnerName + "_updated",
		"email":       "updated_email@test.com",
	}

	updateBytes, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.partner/%d", partnerID), bytes.NewBuffer(updateBytes))
	updateReq.Header.Set("Content-Type", "application/json")
	updateW := httptest.NewRecorder()
	router.engine.ServeHTTP(updateW, updateReq)

	if updateW.Code != http.StatusOK {
		t.Fatalf("Expected status 200 OK, got %d: %s", updateW.Code, updateW.Body.String())
	}

	var updateResp map[string]interface{}
	if err := json.Unmarshal(updateW.Body.Bytes(), &updateResp); err != nil {
		t.Fatalf("Failed to parse update response: %v", err)
	}

	// Response ID must remain the original ID, not the injected 999999
	respID := int64(updateResp["id"].(float64))
	if respID != partnerID {
		t.Errorf("Expected response ID %d, got %d (readonly id was not stripped)", partnerID, respID)
	}

	record := updateResp["record"].(map[string]interface{})
	if record["name"] != partnerName+"_updated" {
		t.Errorf("Expected updated name '%s', got '%v'", partnerName+"_updated", record["name"])
	}
	if record["email"] != "updated_email@test.com" {
		t.Errorf("Expected updated email 'updated_email@test.com', got '%v'", record["email"])
	}

	// Verify in database / GET that record is accessible at original ID
	getReq := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/res.partner/%d", partnerID), nil)
	getW := httptest.NewRecorder()
	router.engine.ServeHTTP(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Errorf("Expected GET at original ID to return 200, got %d", getW.Code)
	}
}

// TestAPI_ResponsePayloadFiltering_ListAndPagination tests response structure and pagination metadata in list requests
func TestAPI_ResponsePayloadFiltering_ListAndPagination(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	tag := uniqueModelTestSuffix("listtag")
	for i := 1; i <= 4; i++ {
		_, err := pool.Exec(ctx, `
			INSERT INTO res_partner (name, email, active)
			VALUES ($1, $2, $3)
		`, fmt.Sprintf("List Partner %s %d", tag, i), fmt.Sprintf("list_%s_%d@test.com", tag, i), true)
		if err != nil {
			t.Fatalf("Failed to seed partner: %v", err)
		}
	}

	t.Run("list without pagination params has no pagination object", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/res.partner", nil)
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if resp["model"] != "res.partner" {
			t.Errorf("Expected model 'res.partner', got '%v'", resp["model"])
		}
		if _, hasCount := resp["count"]; !hasCount {
			t.Error("Expected 'count' field in response")
		}
		if _, hasRecords := resp["records"]; !hasRecords {
			t.Error("Expected 'records' field in response")
		}
		if _, hasPagination := resp["pagination"]; hasPagination {
			t.Error("Did not expect 'pagination' object when pagination was not requested")
		}
	})

	t.Run("list with pagination params includes pagination metadata", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/res.partner?limit=2&offset=0&include_total=true", nil)
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		pagObj, ok := resp["pagination"].(map[string]interface{})
		if !ok {
			t.Fatalf("Expected 'pagination' object in response, got: %v", resp["pagination"])
		}

		if pagObj["limit"] != float64(2) {
			t.Errorf("Expected pagination.limit 2, got %v", pagObj["limit"])
		}
		if pagObj["offset"] != float64(0) {
			t.Errorf("Expected pagination.offset 0, got %v", pagObj["offset"])
		}
		if pagObj["has_prev"] != false {
			t.Errorf("Expected has_prev false at offset 0, got %v", pagObj["has_prev"])
		}
		if _, hasTotal := pagObj["total"]; !hasTotal {
			t.Error("Expected pagination.total to be present")
		}

		records, ok := resp["records"].([]interface{})
		if !ok || len(records) > 2 {
			t.Errorf("Expected at most 2 records with limit=2, got %d", len(records))
		}
	})
}

// TestAPI_ResponsePayloadFiltering_SearchRead tests the response structure of POST search_read
func TestAPI_ResponsePayloadFiltering_SearchRead(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	prefix := uniqueModelTestSuffix("srtest")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ($1, $2, $3), ($4, $5, $6)
	`, prefix+" Partner 1", prefix+"1@test.com", true,
		prefix+" Partner 2", prefix+"2@test.com", true)
	if err != nil {
		t.Fatalf("Failed to insert search_read test records: %v", err)
	}

	searchPayload := map[string]interface{}{
		"domain": []interface{}{
			[]interface{}{"name", "like", prefix + "%"},
		},
		"limit": 10,
	}

	bodyBytes, _ := json.Marshal(searchPayload)
	req := httptest.NewRequest("POST", "/api/v1/res.partner/search_read", bytes.NewBuffer(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse search_read response: %v", err)
	}

	if resp["model"] != "res.partner" {
		t.Errorf("Expected model 'res.partner', got '%v'", resp["model"])
	}

	records, ok := resp["records"].([]interface{})
	if !ok {
		t.Fatalf("Expected 'records' array in search_read response, got: %T", resp["records"])
	}

	count, ok := resp["count"].(float64)
	if !ok || int(count) != len(records) {
		t.Errorf("Expected 'count' (%v) to match records length (%d)", resp["count"], len(records))
	}

	if len(records) < 2 {
		t.Errorf("Expected at least 2 records matching domain, got %d", len(records))
	}
}

// TestAPI_ResponsePayloadFiltering_DeleteRecord verifies response payload structure on deletion
func TestAPI_ResponsePayloadFiltering_DeleteRecord(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	var partnerID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, active)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Partner To Delete", "delete_test@test.com", true).Scan(&partnerID)
	if err != nil {
		t.Fatalf("Failed to create partner for deletion: %v", err)
	}

	delReq := httptest.NewRequest("DELETE", fmt.Sprintf("/api/v1/res.partner/%d", partnerID), nil)
	delW := httptest.NewRecorder()
	router.engine.ServeHTTP(delW, delReq)

	if delW.Code != http.StatusOK {
		t.Fatalf("Expected status 200 OK on DELETE, got %d: %s", delW.Code, delW.Body.String())
	}

	var delResp map[string]interface{}
	if err := json.Unmarshal(delW.Body.Bytes(), &delResp); err != nil {
		t.Fatalf("Failed to parse DELETE response: %v", err)
	}

	if delResp["model"] != "res.partner" {
		t.Errorf("Expected model 'res.partner', got '%v'", delResp["model"])
	}
	if int64(delResp["id"].(float64)) != partnerID {
		t.Errorf("Expected id %d, got %v", partnerID, delResp["id"])
	}
	if delResp["message"] != "Record deleted successfully" {
		t.Errorf("Expected message 'Record deleted successfully', got '%v'", delResp["message"])
	}

	// Verify record no longer exists
	getReq := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/res.partner/%d", partnerID), nil)
	getW := httptest.NewRecorder()
	router.engine.ServeHTTP(getW, getReq)
	if getW.Code != http.StatusNotFound {
		t.Errorf("Expected 404 Not Found after deletion, got %d", getW.Code)
	}
}
