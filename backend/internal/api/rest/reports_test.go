package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/buya-v/godo/internal/report"
	"github.com/buya-v/godo/internal/testutil"
)

func TestReportEndpoints(t *testing.T) {
	t.Parallel()

	router, pool := setupTestRouter(t)
	ctx := context.Background()

	// Ensure ir_actions_report table exists
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS ir_actions_report (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		model VARCHAR(255) NOT NULL,
		report_type VARCHAR(32) DEFAULT 'pdf',
		report_name VARCHAR(255),
		template TEXT,
		print_report_name VARCHAR(255),
		multi BOOLEAN DEFAULT FALSE,
		attachment VARCHAR(255),
		binding_model_id INTEGER,
		binding_type VARCHAR(32) DEFAULT 'report',
		active BOOLEAN DEFAULT TRUE,
		create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := pool.Exec(ctx, createTableSQL); err != nil {
		t.Fatalf("failed to create ir_actions_report table: %v", err)
	}
	// The shared test database already holds the legacy core-migration table
	// (binding_model, no binding_model_id), so CREATE TABLE IF NOT EXISTS is a
	// no-op there and the renamed FK column must be added explicitly.
	if _, err := pool.Exec(ctx, `ALTER TABLE ir_actions_report ADD COLUMN IF NOT EXISTS binding_model_id INTEGER`); err != nil {
		t.Fatalf("failed to add ir_actions_report.binding_model_id: %v", err)
	}

	// Initialize report engine
	report.InitReportEngine(pool, router.registry)

	// Create test partner
	partnerID := testutil.GetTestPartnerID(ctx, pool, t)

	// Create test report action
	var reportID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO ir_actions_report (name, model, report_type, report_name, multi, active)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, "Test Partner Report", "res.partner", "pdf", "test_partner_report", false, true).Scan(&reportID)
	if err != nil {
		t.Fatalf("failed to insert test report: %v", err)
	}

	t.Run("GetReportInfo Success", func(t *testing.T) {
		req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/report/%d", reportID), nil)
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Failed to parse JSON response: %v", err)
		}

		if resp["name"] != "Test Partner Report" {
			t.Errorf("Expected name 'Test Partner Report', got %v", resp["name"])
		}
		if resp["model"] != "res.partner" {
			t.Errorf("Expected model 'res.partner', got %v", resp["model"])
		}
		if resp["report_type"] != "pdf" {
			t.Errorf("Expected report_type 'pdf', got %v", resp["report_type"])
		}
	})

	t.Run("GetReportInfo Invalid ID", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/report/invalid", nil)
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}
	})

	t.Run("GetReportInfo Not Found", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/v1/report/999999", nil)
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status 404, got %d", w.Code)
		}
	})

	t.Run("GenerateReport JSON Body", func(t *testing.T) {
		reqBody := GenerateReportRequest{
			IDs: []int64{partnerID},
		}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/report/%d/generate", reportID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}

		if w.Header().Get("Content-Type") != "application/pdf" {
			t.Errorf("Expected Content-Type 'application/pdf', got %q", w.Header().Get("Content-Type"))
		}
		if w.Header().Get("Content-Disposition") != `attachment; filename="test_partner_report.pdf"` {
			t.Errorf("Expected Content-Disposition header, got %q", w.Header().Get("Content-Disposition"))
		}
		if len(w.Body.Bytes()) == 0 {
			t.Error("Expected non-empty report content")
		}
	})

	t.Run("GenerateReport Query Param", func(t *testing.T) {
		req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/report/%d/generate?ids=%d", reportID, partnerID), nil)
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Type") != "application/pdf" {
			t.Errorf("Expected Content-Type 'application/pdf', got %q", w.Header().Get("Content-Type"))
		}
	})

	t.Run("GenerateReport Missing IDs", func(t *testing.T) {
		req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/report/%d/generate", reportID), bytes.NewReader([]byte("{}")))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}
	})

	t.Run("GenerateReport Invalid Report ID", func(t *testing.T) {
		reqBody := GenerateReportRequest{
			IDs: []int64{partnerID},
		}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest("POST", "/api/v1/report/not-a-number/generate", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400, got %d", w.Code)
		}
	})

	t.Run("GenerateReport Non Existent Report ID", func(t *testing.T) {
		reqBody := GenerateReportRequest{
			IDs: []int64{partnerID},
		}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest("POST", "/api/v1/report/9999999/generate", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected status 500, got %d", w.Code)
		}
	})
}
