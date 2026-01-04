package rest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"godo/internal/testutil"
)

// exportTestCounter provides unique identifiers for test isolation
var exportTestCounter int64

// uniqueExportLogin generates a unique login for test isolation
func uniqueExportLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&exportTestCounter, 1))
}

func TestExport(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test records with unique logins
	ctx := context.Background()
	login1 := uniqueExportLogin("user1")
	login2 := uniqueExportLogin("user2")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "User 1", login1, login1+"@test.com", true,
		"User 2", login2, login2+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test GET /api/v1/res.users/export
	req := httptest.NewRequest("GET", "/api/v1/res.users/export", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Check Content-Type
	contentType := w.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/csv") {
		t.Errorf("Expected Content-Type to contain 'text/csv', got '%s'", contentType)
	}

	// Check Content-Disposition
	contentDisposition := w.Header().Get("Content-Disposition")
	if !strings.Contains(contentDisposition, "attachment") {
		t.Errorf("Expected Content-Disposition to contain 'attachment', got '%s'", contentDisposition)
	}

	// Parse CSV
	csvReader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := csvReader.ReadAll()
	if err != nil {
		t.Fatalf("Failed to parse CSV: %v", err)
	}

	if len(records) < 2 {
		t.Errorf("Expected at least 2 rows (header + data), got %d", len(records))
	}

	// Check header row
	if len(records) > 0 {
		header := records[0]
		if len(header) == 0 {
			t.Error("Expected header row to have columns")
		}
	}
}

func TestExportWithDomain(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test records with unique logins
	ctx := context.Background()
	login1 := uniqueExportLogin("export1")
	login2 := uniqueExportLogin("export2")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)
	`, "Export User 1", login1, login1+"@test.com", true,
		"Export User 2", login2, login2+"@test.com", false)
	if err != nil {
		t.Fatalf("Failed to create test records: %v", err)
	}

	// Test export with domain filter (active=true)
	domain := `[["active","=",true]]`
	req := httptest.NewRequest("GET", "/api/v1/res.users/export?domain="+domain, nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Parse CSV
	csvReader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := csvReader.ReadAll()
	if err != nil {
		t.Fatalf("Failed to parse CSV: %v", err)
	}

	// Should have at least header + 1 active user
	if len(records) < 2 {
		t.Errorf("Expected at least 2 rows (header + data), got %d", len(records))
	}
}

func TestExportWithFields(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create test record with unique login
	ctx := context.Background()
	login := uniqueExportLogin("fieldtest")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
	`, "Field Test User", login, login+"@test.com", true)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Test export with specific fields
	req := httptest.NewRequest("GET", "/api/v1/res.users/export?fields=id,name,email", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Parse CSV
	csvReader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := csvReader.ReadAll()
	if err != nil {
		t.Fatalf("Failed to parse CSV: %v", err)
	}

	// Check header has only specified fields
	if len(records) > 0 {
		header := records[0]
		expectedFields := []string{"id", "name", "email"}
		if len(header) != len(expectedFields) {
			t.Errorf("Expected %d columns, got %d", len(expectedFields), len(header))
		}
	}
}

func TestExportWithLimit(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Create multiple test records with unique logins
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		login := uniqueExportLogin(fmt.Sprintf("limituser%d", i))
		name := fmt.Sprintf("Limit User %d", i)
		email := login + "@test.com"
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, name, login, email, true)
		if err != nil {
			t.Fatalf("Failed to create test record: %v", err)
		}
	}

	// Test export with limit
	req := httptest.NewRequest("GET", "/api/v1/res.users/export?limit=2", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Parse CSV
	csvReader := csv.NewReader(strings.NewReader(w.Body.String()))
	records, err := csvReader.ReadAll()
	if err != nil {
		t.Fatalf("Failed to parse CSV: %v", err)
	}

	// Should have header + at most 2 data rows
	if len(records) > 3 {
		t.Errorf("Expected at most 3 rows (header + 2 data), got %d", len(records))
	}
}

func TestExportEmptyResult(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Test export with domain that matches no records
	domain := `[["name","=","NonExistentUser"]]`
	req := httptest.NewRequest("GET", "/api/v1/res.users/export?domain="+domain, nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	// Should return JSON message for empty result
	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		// If it's CSV, that's also acceptable
		return
	}

	if message, ok := response["message"].(string); ok {
		if !strings.Contains(message, "No records") {
			t.Errorf("Expected message about no records, got '%s'", message)
		}
	}
}

func TestExportInvalidModel(t *testing.T) {
	router, _ := setupTestRouter(t)

	// Test export with invalid model
	req := httptest.NewRequest("GET", "/api/v1/invalid.model/export", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

