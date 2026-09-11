package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"valid positive", "123", 123, false},
		{"valid large", "9223372036854775807", 9223372036854775807, false},
		{"valid one", "1", 1, false},
		{"valid zero", "0", 0, false},
		{"negative", "-5", -5, false},
		{"empty string", "", 0, true},
		{"non-numeric", "abc", 0, true},
		{"mixed", "123abc", 123, false},    // Sscanf parses until non-digit
		{"float", "123.45", 123, false},    // Sscanf parses until decimal
		{"whitespace", " 123", 123, false}, // Sscanf handles leading whitespace
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseID(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseID(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseID(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// TestExecuteActionInvalidID tests ExecuteAction with invalid action ID
func TestExecuteActionInvalidID(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/actions/window/invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExecuteActionUnknownType tests ExecuteAction with unknown action type
func TestExecuteActionUnknownType(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/actions/unknown/1", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExecuteWindowActionNotFound tests ExecuteAction when window action doesn't exist
func TestExecuteWindowActionNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/actions/window/999999", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExecuteServerActionNotFound tests ExecuteAction when server action doesn't exist
func TestExecuteServerActionNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/actions/server/999999", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d: %s", w.Code, w.Body.String())
	}
}

// TestExecuteUrlActionNotFound tests ExecuteAction when URL action doesn't exist
func TestExecuteUrlActionNotFound(t *testing.T) {
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/actions/url/999999", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d: %s", w.Code, w.Body.String())
	}
}
