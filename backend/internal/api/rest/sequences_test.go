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

	"github.com/buya-v/godo/internal/sequence"
)

func TestSequences(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	// Initialize sequence service
	sequence.InitSequenceService(pool)

	ctx := context.Background()

	// Use unique sequence code to avoid conflicts with parallel tests
	uniqueCode := fmt.Sprintf("test.seq.%d", time.Now().UnixNano())

	// Create a test sequence
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, suffix, padding, number_next, number_increment, active)
		VALUES ('Test Sequence', $1, 'TEST/', '/END', 4, 1, 1, true)
	`, uniqueCode)
	if err != nil {
		t.Fatalf("Failed to create test sequence: %v", err)
	}

	// 1. Test NextSequence
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/next", uniqueCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("NextSequence: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var nextResp struct {
		Code   string `json:"code"`
		Number string `json:"number"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &nextResp); err != nil {
		t.Fatalf("Failed to decode NextSequence response: %v", err)
	}
	if nextResp.Code != uniqueCode {
		t.Errorf("NextSequence: Expected code %q, got %q", uniqueCode, nextResp.Code)
	}
	if nextResp.Number != "TEST/0001/END" {
		t.Errorf("NextSequence: Expected TEST/0001/END, got %s", nextResp.Number)
	}

	// 2. Test ListSequences
	req = httptest.NewRequest("GET", "/api/v1/sequence", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListSequences: Expected status 200, got %d", w.Code)
	}

	var listResp struct {
		Model   string                   `json:"model"`
		Count   int                      `json:"count"`
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("Failed to decode ListSequences response: %v", err)
	}
	if listResp.Model != "ir.sequence" {
		t.Errorf("ListSequences: Expected model ir.sequence, got %q", listResp.Model)
	}
	if listResp.Count < 1 {
		t.Errorf("ListSequences: Expected count >= 1, got %d", listResp.Count)
	}

	// 3. Test GetSequence
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/sequence/%s", uniqueCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetSequence: Expected status 200, got %d", w.Code)
	}

	var getResp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("Failed to decode GetSequence response: %v", err)
	}
	if getResp["code"] != uniqueCode {
		t.Errorf("GetSequence: Expected code %q, got %v", uniqueCode, getResp["code"])
	}
	if getResp["prefix"] != "TEST/" {
		t.Errorf("GetSequence: Expected prefix 'TEST/', got %v", getResp["prefix"])
	}
	if getResp["suffix"] != "/END" {
		t.Errorf("GetSequence: Expected suffix '/END', got %v", getResp["suffix"])
	}

	// 4. Test ResetSequence (superuser only)
	resetBody := []byte(`{"number_next": 50}`)
	req = httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/reset", uniqueCode), bytes.NewReader(resetBody))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ResetSequence: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resetResp struct {
		Message    string `json:"message"`
		Code       string `json:"code"`
		NumberNext int64  `json:"number_next"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resetResp); err != nil {
		t.Fatalf("Failed to decode ResetSequence response: %v", err)
	}
	if resetResp.NumberNext != 50 {
		t.Errorf("ResetSequence: Expected number_next 50, got %d", resetResp.NumberNext)
	}

	// 5. Test NextSequence after ResetSequence
	req = httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/next", uniqueCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("NextSequence after reset: Expected status 200, got %d", w.Code)
	}
	json.Unmarshal(w.Body.Bytes(), &nextResp)
	if nextResp.Number != "TEST/0050/END" {
		t.Errorf("NextSequence after reset: Expected TEST/0050/END, got %s", nextResp.Number)
	}
}

func TestSequences_GetSequence_NotFound(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)

	nonExistentCode := fmt.Sprintf("nonexistent.%d", time.Now().UnixNano())
	req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/sequence/%s", nonExistentCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404 for nonexistent sequence, got %d", w.Code)
	}
}

func TestSequences_NextWithCompanyID(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)
	ctx := context.Background()

	// Create test company
	var companyID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, created_at, updated_at)
		VALUES ($1, 'rest_co@example.com', TRUE, NOW(), NOW())
		RETURNING id
	`, fmt.Sprintf("REST Company %d", time.Now().UnixNano())).Scan(&companyID)
	if err != nil {
		t.Fatalf("Failed to create company: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", companyID) }()

	code := fmt.Sprintf("rest.co.seq.%d", time.Now().UnixNano())
	_, err = pool.Exec(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, padding, number_next, number_increment, company_id, active)
		VALUES ('REST Co Sequence', $1, 'COMP/', 4, 1, 1, $2, true)
	`, code, companyID)
	if err != nil {
		t.Fatalf("Failed to create company sequence: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code) }()

	// Request next sequence with company_id query parameter
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/next?company_id=%d", code, companyID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Number string `json:"number"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if resp.Number != "COMP/0001" {
		t.Errorf("Expected COMP/0001, got %q", resp.Number)
	}
}

func TestSequences_Reset_ValidationErrors(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)
	ctx := context.Background()

	code := fmt.Sprintf("rest.reset.val.%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, padding, number_next, number_increment, active)
		VALUES ('Validation Test Sequence', $1, 'VAL/', 4, 1, 1, true)
	`, code)
	if err != nil {
		t.Fatalf("Failed to create sequence: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code) }()

	// Case 1: Invalid JSON payload
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/reset", code), bytes.NewReader([]byte(`invalid-json`)))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for invalid JSON, got %d", w.Code)
	}

	// Case 2: number_next < 1 (0)
	zeroPayload := []byte(`{"number_next": 0}`)
	req = httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/reset", code), bytes.NewReader(zeroPayload))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for number_next = 0, got %d", w.Code)
	}

	// Case 3: number_next < 1 (negative)
	negPayload := []byte(`{"number_next": -5}`)
	req = httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/reset", code), bytes.NewReader(negPayload))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for negative number_next, got %d", w.Code)
	}
}

func TestSequences_Reset_ForbiddenForNonSuperuser(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)

	code := fmt.Sprintf("rest.reset.perm.%d", time.Now().UnixNano())

	// Non-superuser request (Bearer 2)
	payload := []byte(`{"number_next": 10}`)
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/reset", code), bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer 2") // regular user
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected status 403 Forbidden for non-superuser, got %d", w.Code)
	}
}

func TestSequences_CallKw_NextByCode(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)
	ctx := context.Background()

	code := fmt.Sprintf("callkw.seq.%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, padding, number_next, number_increment, active)
		VALUES ('CallKW Sequence', $1, 'CKW/', 4, 1, 1, true)
	`, code)
	if err != nil {
		t.Fatalf("Failed to create sequence: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE code = $1", code) }()

	// Call next_by_code via call_kw endpoint with args
	callBody := map[string]interface{}{
		"args": []interface{}{code},
	}
	bodyBytes, _ := json.Marshal(callBody)
	req := httptest.NewRequest("POST", "/api/v1/ir.sequence/call_kw/next_by_code", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resStr string
	if err := json.Unmarshal(w.Body.Bytes(), &resStr); err != nil {
		t.Fatalf("Failed to unmarshal response: %v, body: %s", err, w.Body.String())
	}
	if resStr != "CKW/0001" {
		t.Errorf("Expected CKW/0001, got %q", resStr)
	}

	// Call next_by_code with kwargs
	callKwargsBody := map[string]interface{}{
		"kwargs": map[string]interface{}{
			"code": code,
		},
	}
	bodyBytes2, _ := json.Marshal(callKwargsBody)
	req2 := httptest.NewRequest("POST", "/api/v1/ir.sequence/call_kw/next_by_code", bytes.NewReader(bodyBytes2))
	req2.Header.Set("Authorization", "Bearer admin")
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	router.engine.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d. Body: %s", w2.Code, w2.Body.String())
	}
	var resStr2 string
	json.Unmarshal(w2.Body.Bytes(), &resStr2)
	if resStr2 != "CKW/0002" {
		t.Errorf("Expected CKW/0002, got %q", resStr2)
	}
}

func TestSequences_CallKw_NextByID(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	sequence.InitSequenceService(pool)
	ctx := context.Background()

	code := fmt.Sprintf("callkw.id.%d", time.Now().UnixNano())
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_sequence (name, code, prefix, padding, number_next, number_increment, active)
		VALUES ('CallKW Next By ID', $1, 'IDCKW/', 3, 5, 1, true)
		RETURNING id
	`, code).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create sequence: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM ir_sequence WHERE id = $1", id) }()

	// Call next via call_kw endpoint with ids
	callBody := map[string]interface{}{
		"ids": []int64{id},
	}
	bodyBytes, _ := json.Marshal(callBody)
	req := httptest.NewRequest("POST", "/api/v1/ir.sequence/call_kw/next", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var resStr string
	if err := json.Unmarshal(w.Body.Bytes(), &resStr); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}
	if resStr != "IDCKW/005" {
		t.Errorf("Expected IDCKW/005, got %q", resStr)
	}
}



