package rest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"godo/internal/testutil"
)

// TestGetTranslationsDefault tests getting translations with default language
func TestGetTranslationsDefault(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// SetupI18nRoutes is called in setupTestRouter via SetupRoutes
	req := httptest.NewRequest("GET", "/api/v1/i18n/en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["lang"] != "en_US" {
		t.Errorf("Expected lang 'en_US', got '%v'", response["lang"])
	}
	if response["translations"] == nil {
		t.Error("Expected 'translations' in response")
	}
	if response["locale"] == nil {
		t.Error("Expected 'locale' in response")
	}
}

// TestGetTranslationsFrench tests getting French translations
func TestGetTranslationsFrench(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/fr_FR", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["lang"] != "fr_FR" {
		t.Errorf("Expected lang 'fr_FR', got '%v'", response["lang"])
	}

	// Check locale info is returned
	locale, ok := response["locale"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected locale to be a map")
	}
	if locale["code"] == nil {
		t.Error("Expected 'code' in locale")
	}
}

// TestGetAvailableLanguages tests listing available languages
func TestGetAvailableLanguages(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/languages", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Just verify we got a valid JSON response
	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}
	// Response may be empty or have languages key depending on data
}

// TestSetTranslationInvalidJSON tests setting translation with invalid JSON
func TestSetTranslationInvalidJSON(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBufferString("{invalid}"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestSetTranslationMissingFields tests setting translation with missing required fields
func TestSetTranslationMissingFields(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	// Missing required fields
	payload := map[string]interface{}{
		"name": "test",
		// missing lang and value
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestSetTranslationValid tests setting a valid translation
func TestSetTranslationValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	payload := map[string]interface{}{
		"name":  "test.field",
		"lang":  "en_US",
		"value": "Test Translation",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["message"] == nil {
		t.Error("Expected 'message' in response")
	}
}

// TestFormatDateValid tests formatting a date
func TestFormatDateValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/date?date=2024-01-15&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["formatted"] == nil {
		t.Error("Expected 'formatted' in response")
	}
}

// TestFormatDateTimestamp tests formatting a date from timestamp
func TestFormatDateTimestamp(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/date?date=1705276800&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatDateInvalid tests formatting with invalid date format
func TestFormatDateInvalid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/date?date=not-a-date", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatTimeValid tests formatting a time
func TestFormatTimeValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/time?time=1705276800&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatTimeInvalid tests formatting with invalid time format
func TestFormatTimeInvalid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/time?time=invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatDateTimeValid tests formatting a datetime
func TestFormatDateTimeValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/datetime?datetime=1705276800", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatDateTimeInvalid tests formatting with invalid datetime format
func TestFormatDateTimeInvalid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/datetime?datetime=invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatNumberValid tests formatting a number
func TestFormatNumberValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/number?number=1234.56&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["formatted"] == nil {
		t.Error("Expected 'formatted' in response")
	}
}

// TestFormatNumberWithDecimals tests formatting with custom decimals
func TestFormatNumberWithDecimals(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/number?number=1234.5678&decimals=3", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatNumberInvalid tests formatting with invalid number
func TestFormatNumberInvalid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/number?number=abc", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatCurrencyValid tests formatting currency
func TestFormatCurrencyValid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/currency?amount=1234.56&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["formatted"] == nil {
		t.Error("Expected 'formatted' in response")
	}
	if response["currency"] == nil {
		t.Error("Expected 'currency' in response")
	}
}

// TestFormatCurrencyInvalid tests formatting with invalid amount
func TestFormatCurrencyInvalid(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/currency?amount=xyz", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestGetLocale tests getting locale info
func TestGetLocale(t *testing.T) {
	router, pool := setupTestRouter(t)
	defer testutil.CleanupTestDB(t, pool)

	req := httptest.NewRequest("GET", "/api/v1/i18n/locale/en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &response)

	if response["code"] == nil {
		t.Error("Expected 'code' in response")
	}
	if response["dateFormat"] == nil {
		t.Error("Expected 'dateFormat' in response")
	}
}
