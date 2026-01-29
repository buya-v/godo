package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReorder(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	ctx := context.Background()

	// Ensure sequence field exists for test
	_, _ = pool.Exec(ctx, "ALTER TABLE res_users ADD COLUMN IF NOT EXISTS sequence INTEGER DEFAULT 10")

	// Create test users
	login1 := uniqueLogin("reorder1")
	login2 := uniqueLogin("reorder2")
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, sequence)
		VALUES ('User 1', $1, 'r1@test.com', 10), ('User 2', $2, 'r2@test.com', 20)
	`, login1, login2)
	if err != nil {
		t.Fatalf("Failed to create test users: %v", err)
	}

	// Get IDs
	var id1, id2 int64
	var s1, s2 int
	if err := pool.QueryRow(ctx, "SELECT id, sequence FROM res_users WHERE login = $1", login1).Scan(&id1, &s1); err != nil {
		t.Fatalf("Failed to get id1: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT id, sequence FROM res_users WHERE login = $1", login2).Scan(&id2, &s2); err != nil {
		t.Fatalf("Failed to get id2: %v", err)
	}
	t.Logf("Initial: id1=%d (seq=%d), id2=%d (seq=%d)", id1, s1, id2, s2)

	// Test Reorder (reverse sequence)
	reqBody := map[string]interface{}{
		"record_ids":     []int64{id2, id1},
		"sequence_field": "sequence",
		"start_sequence": 100,
		"increment":      10,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/res.users/reorder", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Reorder: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
	t.Logf("Reorder Response: %s", w.Body.String())
	t.Logf("id1: %d, id2: %d", id1, id2)

	// Verify sequences
	var seq1, seq2 int
	if err := pool.QueryRow(ctx, "SELECT sequence FROM res_users WHERE id = $1", id1).Scan(&seq1); err != nil {
		t.Fatalf("Failed to scan seq1: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT sequence FROM res_users WHERE id = $1", id2).Scan(&seq2); err != nil {
		t.Fatalf("Failed to scan seq2: %v", err)
	}

	if seq2 != 100 || seq1 != 110 {
		t.Errorf("Expected sequences 100 and 110, got %d and %d", seq2, seq1)
	}
}
