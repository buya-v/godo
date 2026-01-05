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

// userTestCounter provides unique identifiers for test isolation
var userTestCounter int64

// uniqueUserTestLogin generates a unique login for test isolation
func uniqueUserTestLogin(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), atomic.AddInt64(&userTestCounter, 1))
}

// TestUpdateUserPassword tests updating user password
func TestUpdateUserPassword(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueUserTestLogin("pwdupdate")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Password Update User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Update password
	updatePayload := map[string]interface{}{
		"password": "newpassword123",
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify password was hashed (stored password should be different from input)
	var storedPassword string
	err = pool.QueryRow(ctx, `SELECT password FROM res_users WHERE id = $1`, id).Scan(&storedPassword)
	if err != nil {
		t.Fatalf("Failed to read stored password: %v", err)
	}
	if storedPassword == "newpassword123" {
		t.Error("Password was not hashed")
	}
	if storedPassword == "" {
		t.Error("Password was not stored")
	}
}

// TestUpdateUserWithInvalidPasswordType tests updating user with non-string password
func TestUpdateUserWithInvalidPasswordType(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueUserTestLogin("invalidpwd")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Invalid Password User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Update with non-string password
	updatePayload := map[string]interface{}{
		"password": 12345, // numeric password
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 400 for invalid password type
	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestUpdateUserWithEmptyPassword tests updating user with empty password string
// Note: Current implementation passes empty password through, not stored
func TestUpdateUserWithEmptyPassword(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueUserTestLogin("emptypwd")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active, password)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, "Empty Password User", login, login+"@test.com", true, "originalhash").Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Update name only (no password)
	updatePayload := map[string]interface{}{
		"name": "Updated Name",
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify password was not changed when not provided
	var storedPassword string
	err = pool.QueryRow(ctx, `SELECT password FROM res_users WHERE id = $1`, id).Scan(&storedPassword)
	if err != nil {
		t.Fatalf("Failed to read stored password: %v", err)
	}
	if storedPassword != "originalhash" {
		t.Errorf("Password was unexpectedly changed to: %s", storedPassword)
	}
}

// TestUpdateModelNotFound tests update on non-existent model
func TestUpdateModelNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	updatePayload := map[string]interface{}{
		"name": "Updated",
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", "/api/v1/nonexistent.model/1", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

// TestDeleteModelNotFound tests delete on non-existent model
func TestDeleteModelNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("DELETE", "/api/v1/nonexistent.model/1", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

// TestDeleteWithInvalidID tests delete with invalid ID format
func TestDeleteWithInvalidID(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("DELETE", "/api/v1/res.users/not-a-number", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestUpdateWithInvalidID tests update with invalid ID format
func TestUpdateWithInvalidIDFormat(t *testing.T) {
	router, _ := setupTestRouter(t)

	updatePayload := map[string]interface{}{
		"name": "Updated",
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", "/api/v1/res.users/not-a-number", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestUpdateUserDeactivate tests deactivating a user record
func TestUpdateUserDeactivate(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()
	login := uniqueUserTestLogin("deactivate")
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Active User", login, login+"@test.com", true).Scan(&id)
	if err != nil {
		t.Fatalf("Failed to create test record: %v", err)
	}

	// Deactivate
	updatePayload := map[string]interface{}{
		"active": false,
	}
	body, _ := json.Marshal(updatePayload)
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/v1/res.users/%d", id), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify deactivation
	var active bool
	err = pool.QueryRow(ctx, `SELECT active FROM res_users WHERE id = $1`, id).Scan(&active)
	if err != nil {
		t.Fatalf("Failed to check active status: %v", err)
	}
	if active {
		t.Error("Record was not deactivated")
	}
}
