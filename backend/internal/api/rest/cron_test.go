package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/buya-v/godo/internal/cron"
)

func TestCron(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)

	// Initialize scheduler
	cron.InitScheduler(pool)

	// Create test model table for ir_cron if not exists
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS ir_cron (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			model_name VARCHAR(255),
			code VARCHAR(255),
			cron_expression VARCHAR(255),
			interval_number INTEGER DEFAULT 1,
			interval_type VARCHAR(20) DEFAULT 'days',
			numbercall INTEGER DEFAULT -1,
			doall BOOLEAN DEFAULT FALSE,
			nextcall TIMESTAMP,
			lastcall TIMESTAMP,
			priority INTEGER DEFAULT 10,
			user_id INTEGER,
			active BOOLEAN DEFAULT TRUE,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`)

	// Insert a test job
	var jobID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_cron (name, model_name, code, nextcall, active)
		VALUES ('Test Job', 'test.model', 'test_method', NOW(), true)
		RETURNING id
	`).Scan(&jobID)
	if err != nil {
		t.Fatalf("Failed to create test cron job: %v", err)
	}
	// The shared test database is never reset between runs, so remove the job
	// this test created (305 of them had accumulated before this cleanup).
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM ir_cron WHERE id = $1`, jobID); err != nil {
			t.Errorf("cleanup cron job %d: %v", jobID, err)
		}
	})
	t.Logf("Created cron job ID: %d", jobID)

	// Test ListCronJobs
	req := httptest.NewRequest("GET", "/api/v1/cron", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListCronJobs: Expected status 200, got %d", w.Code)
	}

	var listResp struct {
		Records []map[string]interface{} `json:"records"`
	}
	json.Unmarshal(w.Body.Bytes(), &listResp)
	if len(listResp.Records) == 0 {
		t.Error("Expected at least 1 cron job")
	}

	// Test GetCronJob
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/cron/%d", jobID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetCronJob: Expected status 200, got %d", w.Code)
	}

	// Test TriggerCronJob
	req = httptest.NewRequest("POST", fmt.Sprintf("/api/v1/cron/%d/run", jobID), nil)
	req.Header.Set("Authorization", "Bearer admin")
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("TriggerCronJob: Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}
}
