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

func TestFilters(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	ctx := context.Background()

	// Use unique filter name to avoid conflicts with parallel tests
	uniqueFilterName := fmt.Sprintf("Test Filter %d", time.Now().UnixNano())

	// Test CreateFilter
	reqBody := map[string]interface{}{
		"name":       uniqueFilterName,
		"model_id":   "res.users",
		"domain":     []interface{}{},
		"context":    map[string]interface{}{},
		"is_default": true,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/filters", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("CreateFilter: Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var createResp struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(w.Body.Bytes(), &createResp)
	filterID := createResp.ID

	// create_date/write_date are timestamp-without-time-zone columns that must
	// hold UTC. This host runs at +08:00, so a local time.Now() would store a
	// stamp eight hours ahead of the reference.
	var createDate, writeDate time.Time
	if err := pool.QueryRow(ctx,
		"SELECT create_date, write_date FROM ir_filters WHERE id = $1", filterID,
	).Scan(&createDate, &writeDate); err != nil {
		t.Fatalf("read ir_filters timestamps: %v", err)
	}
	nowUTC := time.Now().UTC()
	stamps := []struct {
		name  string
		value time.Time
	}{{"create_date", createDate}, {"write_date", writeDate}}
	for _, s := range stamps {
		wall := time.Date(s.value.Year(), s.value.Month(), s.value.Day(), s.value.Hour(), s.value.Minute(), s.value.Second(), s.value.Nanosecond(), time.UTC)
		if diff := nowUTC.Sub(wall); diff < -time.Minute || diff > time.Minute {
			t.Errorf("ir_filters.%s = %s, want within a minute of the UTC time %s", s.name, wall, nowUTC)
		}
	}

	// Test GetFilters
	req = httptest.NewRequest("GET", "/api/v1/filters?model_id=res.users", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetFilters: Expected status 200, got %d", w.Code)
	}

	// Test GetDefaultFilter
	req = httptest.NewRequest("GET", "/api/v1/filters/default?model_id=res.users", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetDefaultFilter: Expected status 200, got %d", w.Code)
	}

	// Test UpdateFilter
	updateName := "Updated Filter Name"
	updateBody := map[string]interface{}{
		"name": &updateName,
	}
	uBody, _ := json.Marshal(updateBody)
	req = httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/filters/%d", filterID), bytes.NewBuffer(uBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("UpdateFilter: Expected status 200, got %d", w.Code)
	}

	// Test DeleteFilter
	req = httptest.NewRequest("DELETE", fmt.Sprintf("/api/v1/filters/%d", filterID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DeleteFilter: Expected status 200, got %d", w.Code)
	}

	// Cleanup
	_, _ = pool.Exec(ctx, "DELETE FROM ir_filters WHERE id = $1", filterID)
}
