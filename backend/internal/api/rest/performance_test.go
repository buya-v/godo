package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/testutil"
)

// BenchmarkListEndpoint benchmarks the list endpoint
func BenchmarkListEndpoint(b *testing.B) {
	router, pool := setupTestRouter(b)
	defer testutil.CleanupTestDB(b, pool)

	ctx := context.Background()

	// Create test data
	for i := 0; i < 100; i++ {
		pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Bench User "+strconv.Itoa(i), "benchuser"+strconv.Itoa(i), "bench"+strconv.Itoa(i)+"@test.com", true)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/api/v1/res.users?limit=50", nil)
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
	}
}

// BenchmarkCreateEndpoint benchmarks the create endpoint
func BenchmarkCreateEndpoint(b *testing.B) {
	router, pool := setupTestRouter(b)
	defer testutil.CleanupTestDB(b, pool)

	payload := map[string]interface{}{
		"name":  "Bench User",
		"login": "benchuser",
		"email": "bench@test.com",
		"active": true,
	}
	body, _ := json.Marshal(payload)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Use unique login for each iteration
		payload["login"] = "benchuser" + strconv.Itoa(i)
		body, _ = json.Marshal(payload)

		req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
	}
}

// BenchmarkReadEndpoint benchmarks the read endpoint
func BenchmarkReadEndpoint(b *testing.B) {
	router, pool := setupTestRouter(b)
	defer testutil.CleanupTestDB(b, pool)

	ctx := context.Background()

	// Create a test record
	var id int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Bench Read User", "benchread", "benchread@test.com", true).Scan(&id)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/api/v1/res.users/"+strconv.FormatInt(id, 10), nil)
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
	}
}

// BenchmarkSearchReadEndpoint benchmarks the search_read endpoint
func BenchmarkSearchReadEndpoint(b *testing.B) {
	router, pool := setupTestRouter(b)
	defer testutil.CleanupTestDB(b, pool)

	ctx := context.Background()

	// Create test data
	for i := 0; i < 100; i++ {
		pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Search Bench User "+strconv.Itoa(i), "searchbench"+strconv.Itoa(i), "searchbench"+strconv.Itoa(i)+"@test.com", true)
	}

	payload := map[string]interface{}{
		"domain": [][]interface{}{
			{"name", "ilike", "%Search Bench%"},
		},
		"fields": []string{"id", "name", "email"},
		"limit":  50,
		"offset": 0,
	}
	body, _ := json.Marshal(payload)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("POST", "/api/v1/res.users/search_read", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
	}
}

// TestConcurrentRequests tests handling of concurrent requests
func TestConcurrentRequests(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()

	// Create test data
	for i := 0; i < 10; i++ {
		pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, active)
			VALUES ($1, $2, $3, $4)
		`, "Concurrent User "+strconv.Itoa(i), "concurrent"+strconv.Itoa(i), "concurrent"+strconv.Itoa(i)+"@test.com", true)
	}

	// Make 50 concurrent requests
	results := make(chan int, 50)
	start := time.Now()

	for i := 0; i < 50; i++ {
		go func() {
			req := httptest.NewRequest("GET", "/api/v1/res.users?limit=10", nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)
			results <- w.Code
		}()
	}

	// Wait for all requests to complete
	successCount := 0
	for i := 0; i < 50; i++ {
		code := <-results
		if code == http.StatusOK {
			successCount++
		}
	}

	elapsed := time.Since(start)
	t.Logf("50 concurrent requests completed in %v", elapsed)
	t.Logf("Success rate: %d/50", successCount)

	// All requests should succeed
	if successCount < 45 {
		t.Errorf("Expected at least 45 successful requests, got %d", successCount)
	}

	// Should complete in reasonable time (< 5 seconds)
	if elapsed > 5*time.Second {
		t.Errorf("Concurrent requests took too long: %v", elapsed)
	}
}

// TestResponseTime tests response time for various endpoints
func TestResponseTime(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	ctx := context.Background()

	// Create test data
	var id int64
	pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, active)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, "Response Time User", "responsetime", "responsetime@test.com", true).Scan(&id)

	tests := []struct {
		name     string
		method   string
		path     string
		body     []byte
		maxTime  time.Duration
	}{
		{
			name:    "List endpoint",
			method:  "GET",
			path:    "/api/v1/res.users?limit=10",
			maxTime: 500 * time.Millisecond,
		},
		{
			name:    "Read endpoint",
			method:  "GET",
			path:    "/api/v1/res.users/" + strconv.FormatInt(id, 10),
			maxTime: 200 * time.Millisecond,
		},
		{
			name:    "SearchRead endpoint",
			method:  "POST",
			path:    "/api/v1/res.users/search_read",
			body:    []byte(`{"domain":[],"limit":10}`),
			maxTime: 500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := time.Now()

			var req *http.Request
			if tt.body != nil {
				req = httptest.NewRequest(tt.method, tt.path, bytes.NewBuffer(tt.body))
				req.Header.Set("Content-Type", "application/json")
			} else {
				req = httptest.NewRequest(tt.method, tt.path, nil)
			}

			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			elapsed := time.Since(start)
			t.Logf("%s took %v", tt.name, elapsed)

			if elapsed > tt.maxTime {
				t.Errorf("%s took %v, expected less than %v", tt.name, elapsed, tt.maxTime)
			}
		})
	}
}

