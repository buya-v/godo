package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestGlobalSearch(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	ctx := context.Background()

	// Ensure city field exists for test
	_, _ = pool.Exec(ctx, "ALTER TABLE res_partner ADD COLUMN IF NOT EXISTS city VARCHAR(255)")

	// Use unique partner names to avoid conflicts with parallel tests
	uniqueSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	partnerName1 := fmt.Sprintf("Search Partner %s", uniqueSuffix)
	partnerName2 := fmt.Sprintf("Another Partner %s", uniqueSuffix)
	_, err := pool.Exec(ctx, `
		INSERT INTO res_partner (name, email, active, city)
		VALUES ($1, 'search1@test.com', true, 'New York'), ($2, 'another@test.com', true, 'London')
	`, partnerName1, partnerName2)
	if err != nil {
		t.Fatalf("Failed to create test partners: %v", err)
	}

	// Test search with results - search for our unique string
	searchQuery := fmt.Sprintf("Search Partner %s", uniqueSuffix)
	req := httptest.NewRequest("GET", "/api/v1/search?q="+url.QueryEscape(searchQuery), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response GlobalSearchResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response.Query != searchQuery {
		t.Errorf("Expected query '%s', got '%s'", searchQuery, response.Query)
	}

	// Partner should be in results
	found := false
	for _, res := range response.Results {
		if res.Model == "res.partner" {
			found = true
			if len(res.Records) == 0 {
				t.Error("Expected at least one partner in search results")
			}
			break
		}
	}
	if !found {
		t.Error("Expected res.partner in search results")
	}

	// Test search with no results
	req = httptest.NewRequest("GET", "/api/v1/search?q=NonExistentQuery", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	for _, res := range response.Results {
		if len(res.Records) > 0 {
			t.Errorf("Expected 0 records for model %s, got %d", res.Model, len(res.Records))
		}
	}

	// Test search without query
	req = httptest.NewRequest("GET", "/api/v1/search", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for empty query, got %d", w.Code)
	}
}

func TestSearchableModels(t *testing.T) {
	t.Parallel()

	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/search/models", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response struct {
		Models []map[string]interface{} `json:"models"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if len(response.Models) == 0 {
		t.Error("Expected at least one searchable model")
	}

	found := false
	for _, m := range response.Models {
		if m["model"] == "res.partner" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Expected res.partner to be in searchable models")
	}
}

func TestGlobalSearchWithModelsParam(t *testing.T) {
	t.Parallel()

	router, _ := setupTestRouter(t)

	// Search only for users (should be empty as we didn't create any test users)
	req := httptest.NewRequest("GET", "/api/v1/search?q=Test&models=res.users", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response GlobalSearchResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	for _, res := range response.Results {
		if res.Model != "res.users" {
			t.Errorf("Got unexpected model in filtered search: %s", res.Model)
		}
	}
}
