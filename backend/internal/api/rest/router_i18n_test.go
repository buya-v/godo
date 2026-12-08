package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"
)

// TestGetTranslationsDefault tests getting translations with default language
func TestGetTranslationsDefault(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBufferString("{invalid}"))
	req.Header.Set("Content-Type", "application/json")
	// The translation write route needs an authenticated caller (G1).
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestSetTranslationMissingFields tests setting translation with missing required fields
func TestSetTranslationMissingFields(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// Missing required fields
	payload := map[string]interface{}{
		"name": "test",
		// missing lang and value
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	// The translation write route needs an authenticated caller (G1).
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestSetTranslationValid tests setting a valid translation
func TestSetTranslationValid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	payload := map[string]interface{}{
		"name":  "test.field",
		"lang":  "en_US",
		"value": "Test Translation",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/api/v1/i18n/translation", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	// The translation write route needs an authenticated caller (G1).
	req.Header.Set("Authorization", "Bearer admin")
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
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/date?date=1705276800&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatDateInvalid tests formatting with invalid date format
func TestFormatDateInvalid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/date?date=not-a-date", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatTimeValid tests formatting a time
func TestFormatTimeValid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/time?time=1705276800&lang=en_US", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatTimeInvalid tests formatting with invalid time format
func TestFormatTimeInvalid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/time?time=invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatDateTimeValid tests formatting a datetime
func TestFormatDateTimeValid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/datetime?datetime=1705276800", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatDateTimeInvalid tests formatting with invalid datetime format
func TestFormatDateTimeInvalid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/datetime?datetime=invalid", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatNumberValid tests formatting a number
func TestFormatNumberValid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/number?number=1234.5678&decimals=3", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}
}

// TestFormatNumberInvalid tests formatting with invalid number
func TestFormatNumberInvalid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/number?number=abc", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestFormatCurrencyValid tests formatting currency
func TestFormatCurrencyValid(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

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
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/i18n/format/currency?amount=xyz", nil)
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

// TestGetLocale tests getting locale info
func TestGetLocale(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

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

// translationSecurityFixture is a self-contained principal/model setup for the
// translation authorization tests. It registers a real model in the global
// registry backed by a real table with a company_id column, two Organisations,
// a reader (read-only ACL, member of orgA) and a writer (read+write ACL, member
// of orgA), and three records: one visible to both, one in orgB (hidden by the
// Organisation scope) and one in orgA hidden from the reader by an ir.rule.
type translationSecurityFixture struct {
	pool         *db.Pool
	service      *security.Service
	reg          *registry.Registry
	model        string
	suffix       string
	reader       int64
	writer       int64
	visibleID    int64
	otherOrgID   int64
	ruleHiddenID int64
}

func setupTranslationSecurityFixture(t *testing.T) *translationSecurityFixture {
	t.Helper()
	base, pool := setupTestRouter(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano(), testutil.UniqueID())
	model := "x.trl_" + suffix
	table := "x_trl_" + suffix
	f := &translationSecurityFixture{pool: pool, reg: base.registry, model: model, suffix: suffix}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	var orgA, orgB int64
	must(pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "trl_a_"+suffix).Scan(&orgA))
	must(pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "trl_b_"+suffix).Scan(&orgB))

	_, _ = pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		company_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, table))
	must(err)
	if !f.reg.Exists(model) {
		must(f.reg.Register(registry.NewModel(model, table, "Translation Fixture", "", map[string]*registry.Field{
			"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
			"company_id": registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		})))
	}
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('visible', $1) RETURNING id", table), orgA).Scan(&f.visibleID))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('other org', $1) RETURNING id", table), orgB).Scan(&f.otherOrgID))
	must(pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, company_id) VALUES ('rule hidden', $1) RETURNING id", table), orgA).Scan(&f.ruleHiddenID))

	var modelID int64
	must(pool.QueryRow(ctx, "INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual') RETURNING id", model, model).Scan(&modelID))

	newUser := func(role string, write bool) (int64, int64) {
		var uid, gid int64
		must(pool.QueryRow(ctx,
			"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,'x',TRUE,FALSE,$3,'en_US','UTC') RETURNING id",
			"Translation "+role, "trl_"+role+"_"+suffix, orgA).Scan(&uid))
		must(pool.QueryRow(ctx, "INSERT INTO res_groups (name, comment) VALUES ($1, 'translation security') RETURNING id", "trl_"+role+"_"+suffix).Scan(&gid))
		_, err := pool.Exec(ctx, "INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)", uid, gid)
		must(err)
		_, err = pool.Exec(ctx,
			"INSERT INTO ir_model_access (name, model_id, group_id, perm_read, perm_write, perm_create, perm_unlink, active) VALUES ($1,$2,$3,TRUE,$4,$4,$4,TRUE)",
			"trl_access_"+role+"_"+suffix, modelID, gid, write)
		must(err)
		return uid, gid
	}
	var readerGroup, writerGroup int64
	f.reader, readerGroup = newUser("reader", false)
	f.writer, writerGroup = newUser("writer", true)

	f.service = security.NewService(pool)
	must(f.service.SetUserOrganisations(ctx, f.reader, []int64{orgA}))
	must(f.service.SetUserOrganisations(ctx, f.writer, []int64{orgA}))

	// The reader's group sees every record except ruleHidden.
	var ruleID int64
	must(pool.QueryRow(ctx,
		"INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global) VALUES ($1,$2,$3,$4,TRUE,FALSE) RETURNING id",
		"trl_rule_"+suffix, modelID, fmt.Sprintf(`[["id", "!=", %d]]`, f.ruleHiddenID), []int32{int32(readerGroup)}).Scan(&ruleID))
	_, err = pool.Exec(ctx, "INSERT INTO rule_group_rel (rule_id, group_id) VALUES ($1, $2)", ruleID, readerGroup)
	must(err)
	must(f.service.LoadAccessRights(ctx))
	must(f.service.LoadRecordRules(ctx))

	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, "DELETE FROM ir_translation WHERE name LIKE $1", model+",%")
		_, _ = pool.Exec(clean, "DELETE FROM ir_rule WHERE id = $1", ruleID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_model_access WHERE model_id = $1", modelID)
		_, _ = pool.Exec(clean, "DELETE FROM ir_model WHERE id = $1", modelID)
		_, _ = pool.Exec(clean, "DELETE FROM res_groups WHERE id = ANY($1)", []int64{readerGroup, writerGroup})
		_, _ = pool.Exec(clean, "DELETE FROM res_users WHERE id = ANY($1)", []int64{f.reader, f.writer})
		_, _ = pool.Exec(clean, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table))
	})
	return f
}

// engine builds the production middleware chain for one caller: uid as the
// optional auth middleware leaves it (0 = anonymous), then the real
// SecurityMiddleware, which builds the security context and the ORM
// environment with the caller's Organisation scope.
func (f *translationSecurityFixture) engine(uid int64) *gin.Engine {
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", uid)
		c.Next()
	})
	engine.Use(middleware.SecurityMiddleware(f.service, f.pool))
	router := NewRouter(engine, f.pool, f.reg)
	router.SetupRoutes()
	return engine
}

func (f *translationSecurityFixture) seed(t *testing.T, resID int64, value string) int64 {
	t.Helper()
	var id int64
	if err := f.pool.QueryRow(context.Background(),
		"INSERT INTO ir_translation (name, res_id, lang, value, state) VALUES ($1, $2, 'fr_FR', $3, 'translated') RETURNING id",
		f.model+",name", resID, value).Scan(&id); err != nil {
		t.Fatalf("seed translation: %v", err)
	}
	return id
}

func (f *translationSecurityFixture) count(t *testing.T, where string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM ir_translation WHERE "+where, args...).Scan(&n); err != nil {
		t.Fatalf("count translations: %v", err)
	}
	return n
}

func serve(engine *gin.Engine, method, path string, body []byte) *httptest.ResponseRecorder {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w
}

// TestTranslationWriteRequiresAuthentication: an anonymous upsert is refused
// with 401, a caller without write access on the translated model with 403,
// and neither leaves a row behind; a caller with write access succeeds.
func TestTranslationWriteRequiresAuthentication(t *testing.T) {
	f := setupTranslationSecurityFixture(t)
	marker := "planted_" + f.suffix
	body := func(resID int64) []byte {
		b, _ := json.Marshal(map[string]interface{}{"name": f.model + ",name", "res_id": resID, "lang": "fr_FR", "value": marker})
		return b
	}

	cases := []struct {
		name string
		uid  int64
		want int
	}{
		{"anonymous", 0, http.StatusUnauthorized},
		{"reader without write access", f.reader, http.StatusForbidden},
	}
	for _, tc := range cases {
		w := serve(f.engine(tc.uid), http.MethodPost, "/api/v1/i18n/translation", body(f.visibleID))
		if w.Code != tc.want {
			t.Errorf("%s: expected %d, got %d: %s", tc.name, tc.want, w.Code, w.Body.String())
		}
		if n := f.count(t, "value = $1", marker); n != 0 {
			t.Fatalf("%s: refused write left %d translation rows", tc.name, n)
		}
	}

	w := serve(f.engine(f.writer), http.MethodPost, "/api/v1/i18n/translation", body(f.visibleID))
	if w.Code != http.StatusOK {
		t.Fatalf("writer: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "value = $1", marker); n != 1 {
		t.Fatalf("writer: expected 1 translation row, got %d", n)
	}

	// A record outside the writer's Organisation is not writable either.
	w = serve(f.engine(f.writer), http.MethodPost, "/api/v1/i18n/translation", body(f.otherOrgID))
	if w.Code != http.StatusForbidden {
		t.Errorf("writer on other-org record: expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "value = $1 AND res_id = $2", marker, f.otherOrgID); n != 0 {
		t.Fatalf("writer on other-org record: refused write left %d rows", n)
	}
}

// TestTranslationDeleteRequiresWritePermission: delete needs an authenticated
// caller with write access on the translated model.
func TestTranslationDeleteRequiresWritePermission(t *testing.T) {
	f := setupTranslationSecurityFixture(t)
	id := f.seed(t, f.visibleID, "delete_me_"+f.suffix)
	path := fmt.Sprintf("/api/v1/i18n/translation/%d", id)

	cases := []struct {
		name string
		uid  int64
		want int
	}{
		{"anonymous", 0, http.StatusUnauthorized},
		{"reader without write access", f.reader, http.StatusForbidden},
	}
	for _, tc := range cases {
		w := serve(f.engine(tc.uid), http.MethodDelete, path, nil)
		if w.Code != tc.want {
			t.Errorf("%s: expected %d, got %d: %s", tc.name, tc.want, w.Code, w.Body.String())
		}
		if n := f.count(t, "id = $1", id); n != 1 {
			t.Fatalf("%s: refused delete removed the translation (rows=%d)", tc.name, n)
		}
	}

	w := serve(f.engine(f.writer), http.MethodDelete, path, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("writer: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "id = $1", id); n != 0 {
		t.Fatalf("writer: translation still present after delete")
	}
}

// TestTranslationListRequiresAuthentication: an anonymous client cannot list
// translations, and the public per-language bundle carries no record values.
func TestTranslationListRequiresAuthentication(t *testing.T) {
	f := setupTranslationSecurityFixture(t)
	secret := "anon_secret_" + f.suffix
	f.seed(t, f.visibleID, secret)
	anon := f.engine(0)

	w := serve(anon, http.MethodGet, "/api/v1/i18n/translations?search="+secret, nil)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous list: expected 401, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Errorf("anonymous list leaked a record translation: %s", w.Body.String())
	}

	// The language bundle stays public for the login page, but only with
	// term translations: no record values.
	w = serve(anon, http.MethodGet, "/api/v1/i18n/fr_FR", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("anonymous bundle: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), secret) {
		t.Errorf("anonymous bundle leaked a record translation")
	}
}

// TestTranslationListAppliesRecordAccess: an authenticated caller sees only
// translations of records readable through the ORM -- not those of records in
// another Organisation, nor those hidden by a record rule.
func TestTranslationListAppliesRecordAccess(t *testing.T) {
	f := setupTranslationSecurityFixture(t)
	visible := "vis_" + f.suffix
	otherOrg := "org_" + f.suffix
	ruleHidden := "rul_" + f.suffix
	f.seed(t, f.visibleID, visible)
	f.seed(t, f.otherOrgID, otherOrg)
	f.seed(t, f.ruleHiddenID, ruleHidden)
	reader := f.engine(f.reader)

	w := serve(reader, http.MethodGet, "/api/v1/i18n/translations?lang=fr_FR&search="+f.suffix, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("reader list: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Translations []map[string]interface{} `json:"translations"`
		Total        int                      `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse list: %v", err)
	}
	values := map[string]bool{}
	for _, tr := range resp.Translations {
		if v, ok := tr["value"].(string); ok {
			values[v] = true
		}
	}
	if !values[visible] {
		t.Errorf("reader list is missing the readable record's translation: %s", w.Body.String())
	}
	if values[otherOrg] {
		t.Errorf("reader list leaked another Organisation's record translation")
	}
	if values[ruleHidden] {
		t.Errorf("reader list leaked a record-rule-hidden record translation")
	}
	if resp.Total != 1 {
		t.Errorf("reader list total = %d, want 1 (total must not count hidden rows)", resp.Total)
	}

	// The per-language bundle applies the same filter.
	w = serve(reader, http.MethodGet, "/api/v1/i18n/fr_FR", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("reader bundle: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if !strings.Contains(body, visible) {
		t.Errorf("reader bundle is missing the readable record's translation")
	}
	if strings.Contains(body, otherOrg) || strings.Contains(body, ruleHidden) {
		t.Errorf("reader bundle leaked a hidden record translation")
	}
}

// TestTermTranslationWriteRequiresAdministrator: a term translation (no
// res_id) is the fallback value of the field for every record of the model in
// every Organisation, and the public bundle serves it. Write access on the
// model is not enough to create, change or delete one; an administrator is.
func TestTermTranslationWriteRequiresAdministrator(t *testing.T) {
	f := setupTranslationSecurityFixture(t)
	ctx := context.Background()
	var admin int64
	if err := f.pool.QueryRow(ctx,
		"INSERT INTO res_users (name, login, password, active, is_superuser, lang, tz) VALUES ($1,$2,'x',TRUE,TRUE,'en_US','UTC') RETURNING id",
		"Translation admin", "trl_admin_"+f.suffix).Scan(&admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", admin) })

	defaced := "DEFACED_" + f.suffix
	body, _ := json.Marshal(map[string]interface{}{"name": f.model + ",name", "lang": "fr_FR", "value": defaced})

	// Writer has write on the model but is not an administrator.
	w := serve(f.engine(f.writer), http.MethodPost, "/api/v1/i18n/translation", body)
	if w.Code != http.StatusForbidden {
		t.Errorf("writer POST term: expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "value = $1", defaced); n != 0 {
		t.Fatalf("writer POST term: refused write left %d rows", n)
	}
	if strings.Contains(serve(f.engine(0), http.MethodGet, "/api/v1/i18n/fr_FR", nil).Body.String(), defaced) {
		t.Fatalf("anonymous bundle serves the writer's term translation")
	}

	var termID int64
	if err := f.pool.QueryRow(ctx,
		"INSERT INTO ir_translation (name, res_id, lang, value, state) VALUES ($1, NULL, 'de_DE', $2, 'translated') RETURNING id",
		f.model+",name", "term_"+f.suffix).Scan(&termID); err != nil {
		t.Fatalf("seed term: %v", err)
	}
	path := fmt.Sprintf("/api/v1/i18n/translation/%d", termID)
	w = serve(f.engine(f.writer), http.MethodDelete, path, nil)
	if w.Code != http.StatusForbidden {
		t.Errorf("writer DELETE term: expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "id = $1", termID); n != 1 {
		t.Fatalf("writer DELETE term: refused delete removed the row")
	}

	// An administrator may do both.
	w = serve(f.engine(admin), http.MethodPost, "/api/v1/i18n/translation", body)
	if w.Code != http.StatusOK {
		t.Fatalf("admin POST term: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "value = $1", defaced); n != 1 {
		t.Fatalf("admin POST term: expected 1 row, got %d", n)
	}
	w = serve(f.engine(admin), http.MethodDelete, path, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("admin DELETE term: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if n := f.count(t, "id = $1", termID); n != 0 {
		t.Fatalf("admin DELETE term: row still present")
	}
}
