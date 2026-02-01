package rest

import (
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
		INSERT INTO ir_sequence (name, code, prefix, padding, number_next, number_increment, active)
		VALUES ('Test Sequence', $1, 'TEST/', 4, 1, 1, true)
	`, uniqueCode)
	if err != nil {
		t.Fatalf("Failed to create test sequence: %v", err)
	}

	// Test NextSequence
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/sequence/%s/next", uniqueCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("NextSequence: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var nextResp struct {
		Number string `json:"number"`
	}
	json.Unmarshal(w.Body.Bytes(), &nextResp)
	if nextResp.Number != "TEST/0001" {
		t.Errorf("Expected TEST/0001, got %s", nextResp.Number)
	}

	// Test ListSequences
	req = httptest.NewRequest("GET", "/api/v1/sequence", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListSequences: Expected status 200, got %d", w.Code)
	}

	// Test GetSequence
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/sequence/%s", uniqueCode), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetSequence: Expected status 200, got %d", w.Code)
	}
}
