package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormatDate_Valid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name   string
		query  string
	}{
		{"ISO date", "?date=2024-01-15"},
		{"RFC3339", "?date=2024-01-15T10:30:00Z"},
		{"timestamp", "?date=1705312200"},
		{"with locale", "?date=2024-01-15&lang=fr_FR"},
		{"with de_DE", "?date=2024-01-15&lang=de_DE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/format/date"+tt.query, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d (body: %s)", w.Code, w.Body.String())
			}

			var resp map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("Failed to parse response: %v", err)
			}
			if _, ok := resp["formatted"]; !ok {
				t.Error("Response missing 'formatted' field")
			}
			if _, ok := resp["locale"]; !ok {
				t.Error("Response missing 'locale' field")
			}
		})
	}
}

func TestFormatTime_Valid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name  string
		query string
	}{
		{"RFC3339", "?time=2024-01-15T10:30:00Z"},
		{"timestamp", "?time=1705312200"},
		{"with locale", "?time=2024-01-15T10:30:00Z&lang=de_DE"},
		{"with fr_FR", "?time=2024-01-15T10:30:00Z&lang=fr_FR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/format/time"+tt.query, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d (body: %s)", w.Code, w.Body.String())
			}
		})
	}
}

func TestFormatDateTime_Valid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name  string
		query string
	}{
		{"RFC3339", "?datetime=2024-01-15T10:30:00Z"},
		{"timestamp", "?datetime=1705312200"},
		{"with ja_JP", "?datetime=2024-01-15T10:30:00Z&lang=ja_JP"},
		{"with es_ES", "?datetime=2024-01-15T10:30:00Z&lang=es_ES"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/format/datetime"+tt.query, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d (body: %s)", w.Code, w.Body.String())
			}
		})
	}
}

func TestFormatNumber_Valid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name  string
		query string
	}{
		{"integer", "?number=42"},
		{"decimal", "?number=3.14159"},
		{"negative", "?number=-100.5"},
		{"with decimals", "?number=1234.5678&decimals=4"},
		{"with locale", "?number=1234.56&lang=de_DE"},
		{"zero", "?number=0"},
		{"large number", "?number=1000000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/format/number"+tt.query, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d (body: %s)", w.Code, w.Body.String())
			}
		})
	}
}

func TestFormatCurrency_Valid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name  string
		query string
	}{
		{"basic amount", "?amount=99.99"},
		{"zero", "?amount=0"},
		{"large amount", "?amount=1000000.50"},
		{"with fr_FR", "?amount=99.99&lang=fr_FR"},
		{"negative", "?amount=-50.25"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/format/currency"+tt.query, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status 200, got %d (body: %s)", w.Code, w.Body.String())
			}

			var resp map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("Failed to parse response: %v", err)
			}
			if _, ok := resp["currency"]; !ok {
				t.Error("Response missing 'currency' field")
			}
		})
	}
}

func TestGetLocale_FormatEndpoint(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	tests := []struct {
		name     string
		lang     string
		status   int
		checkKey string
	}{
		{"english", "en_US", http.StatusOK, "dateFormat"},
		{"french", "fr_FR", http.StatusOK, "dateFormat"},
		{"german", "de_DE", http.StatusOK, "decimalPoint"},
		{"japanese", "ja_JP", http.StatusOK, "currency"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/api/v1/i18n/locale/"+tt.lang, nil)
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)

			if w.Code != tt.status {
				t.Errorf("Expected status %d, got %d", tt.status, w.Code)
			}

			var resp map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("Failed to parse response: %v", err)
			}
			if resp["code"] != tt.lang {
				t.Errorf("Expected code '%s', got '%v'", tt.lang, resp["code"])
			}
			if _, ok := resp[tt.checkKey]; !ok {
				t.Errorf("Response missing '%s' field", tt.checkKey)
			}
		})
	}
}
