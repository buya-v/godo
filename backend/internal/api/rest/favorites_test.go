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

func TestFavorites(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	ctx := context.Background()

	// Use unique res_id to avoid conflicts with parallel tests
	uniqueResID := int64(time.Now().UnixNano() % 100000000)

	// Test AddFavorite
	reqBody := map[string]interface{}{
		"res_model": "res.users",
		"res_id":    uniqueResID,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/favorites", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated && w.Code != http.StatusOK {
		t.Errorf("AddFavorite: Expected status 200/201, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Test GetFavorites
	req = httptest.NewRequest("GET", "/api/v1/favorites?model=res.users", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetFavorites: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var getResp struct {
		Favorites []map[string]interface{} `json:"favorites"`
		Count     int                      `json:"count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("Failed to parse GetFavorites response: %v", err)
	}

	if getResp.Count == 0 {
		t.Error("Expected at least 1 favorite")
	}

	// Test CheckFavorite
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/favorites/check?res_model=res.users&res_id=%d", uniqueResID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("CheckFavorite: Expected status 200, got %d", w.Code)
	}

	var checkResp struct {
		IsFavorite bool `json:"is_favorite"`
	}
	json.Unmarshal(w.Body.Bytes(), &checkResp)
	if !checkResp.IsFavorite {
		t.Error("Expected IsFavorite to be true")
	}

	// Test RemoveFavorite
	req = httptest.NewRequest("DELETE", "/api/v1/favorites", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("RemoveFavorite: Expected status 200, got %d", w.Code)
	}

	// Verify removal - check that specific favorite is gone
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/favorites/check?res_model=res.users&res_id=%d", uniqueResID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &checkResp)
	if checkResp.IsFavorite {
		t.Error("Expected IsFavorite to be false after removal")
	}

	// Cleanup our specific favorite
	_, _ = pool.Exec(ctx, "DELETE FROM ir_favorite WHERE res_model = 'res.users' AND res_id = $1", uniqueResID)
}
