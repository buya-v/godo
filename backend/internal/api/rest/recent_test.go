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
)

func TestRecentRecords(t *testing.T) {
	router, pool := setupTestRouter(t)

	ctx := context.Background()

	// Use unique res_id to avoid conflicts with parallel tests
	uniqueResID := int64(time.Now().UnixNano() % 100000000)
	uniqueResName := fmt.Sprintf("Admin User %d", uniqueResID)

	// Ensure write_date column exists (if table exists from previous runs)
	if _, err := pool.Exec(ctx, "ALTER TABLE ir_recent ADD COLUMN IF NOT EXISTS write_date TIMESTAMP DEFAULT NOW()"); err != nil {
		t.Logf("Failed to alter table ir_recent: %v", err)
	}

	// Create test model table for ir_recent if not exists
	_, _ = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS ir_recent (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL,
			model_id VARCHAR(255) NOT NULL,
			res_id INTEGER NOT NULL,
			res_name VARCHAR(255),
			viewed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(user_id, model_id, res_id)
		)
	`)

	// Test TrackRecentRecord
	reqBody := map[string]interface{}{
		"model_id": "res.users",
		"res_id":   uniqueResID,
		"res_name": uniqueResName,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/recent", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("TrackRecentRecord: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Test GetRecentRecords
	req = httptest.NewRequest("GET", "/api/v1/recent", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetRecentRecords: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var getResp struct {
		Records []map[string]interface{} `json:"records"`
		Count   int                      `json:"count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("Failed to parse GetRecentRecords response: %v", err)
	}

	if len(getResp.Records) == 0 {
		t.Error("Expected at least 1 recent record")
	}

	// Test ClearRecentRecords
	req = httptest.NewRequest("DELETE", "/api/v1/recent", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ClearRecentRecords: Expected status 200, got %d", w.Code)
	}

	// Verify clearing
	req = httptest.NewRequest("GET", "/api/v1/recent", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &getResp)
	if len(getResp.Records) != 0 {
		t.Errorf("Expected 0 recent records after clearing, got %d", len(getResp.Records))
	}
}
