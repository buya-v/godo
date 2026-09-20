package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// Each REST model call is one transaction, as in the reference: a call that
// fails part-way must leave nothing behind. JSON-RPC got this in ab1a01f; these
// tests pin the REST handlers to the same behaviour (ORM-010).
//
// The registry is purpose-built rather than the shared test models because the
// failure has to happen *after* the parent row is written: res.users carries a
// declared groups_id junction, so a create can insert the user and only then
// fail on the many2many link.
func newTransactionTestRouter(t *testing.T, extraUserFields ...map[string]*registry.Field) (*Router, *db.Pool, *registry.Registry) {
	t.Helper()
	pool := testutil.SharedTestDB(t)

	userFields := map[string]*registry.Field{
		"name":     registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"login":    registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"password": registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil),
		"active":   registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).
			SetRelationTable("res_groups_users_rel", "uid", "gid"),
	}
	// A test that needs the import handler's parse loop to hit a typed field
	// adds it here rather than editing the shared registry: a declared field
	// with no matching column makes ReadOne select a column that does not
	// exist, which is not what the create tests are exercising.
	for _, extra := range extraUserFields {
		for name, field := range extra {
			userFields[name] = field
		}
	}

	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("res.groups", "res_groups", "Groups", "", map[string]*registry.Field{
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		}),
		registry.NewModel("res.users", "res_users", "Users", "", userFields),
	} {
		if err := reg.Register(model); err != nil {
			t.Fatalf("register %s: %v", model.Name(), err)
		}
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	// Production requests always carry an ORM environment (the security
	// middleware builds it). The transaction wrapper rebinds that environment
	// to the transaction, which is how context-only work such as a model
	// method reaches the same connection. Seed one here so the tests exercise
	// the real path.
	engine.Use(func(c *gin.Context) {
		ctx := env.WithEnv(c.Request.Context(), env.New(c.Request.Context(), pool, 1).Sudo())
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})

	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()
	return router, pool, reg
}

// transactionTestPool mirrors what model methods do in production: prefer the
// pool carried on the request environment (the transaction bound by the
// handler) and fall back to the captured root pool.
func transactionTestPool(ctx context.Context, fallback *db.Pool) *db.Pool {
	if envObj, ok := env.FromContext(ctx); ok && envObj != nil {
		if p, ok := envObj.DB().(*db.Pool); ok && p != nil {
			return p
		}
	}
	return fallback
}

func TestIntegration_RESTCreateThatFailsPartWayLeavesNothing(t *testing.T) {
	router, pool, _ := newTransactionTestRouter(t)
	ctx := context.Background()
	login := fmt.Sprintf("orm010_create_%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = $1", login) })

	// A scalar groups_id passes the handler's record validation (relational
	// fields accept an integer ID) but the many2many writer only accepts
	// command arrays. The user row is inserted first and the link then fails,
	// so without a transaction the row survives.
	body, _ := json.Marshal(map[string]interface{}{
		"name":      "Tx User",
		"login":     login,
		"password":  "s3cret",
		"active":    true,
		"groups_id": 2147483000,
	})
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code == http.StatusCreated {
		t.Fatalf("the create unexpectedly succeeded: %s", w.Body.String())
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&rows); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if rows != 0 {
		t.Fatalf("the failed create left %d user row(s) behind", rows)
	}
}

func TestIntegration_RESTMultiIDWriteThatFailsPartWayLeavesNothing(t *testing.T) {
	router, pool, reg := newTransactionTestRouter(t)
	ctx := context.Background()

	// The REST API has no multi-id write route, so drive the call_kw path the
	// React client uses for bulk writes. The method writes the name over every
	// id and then fails, exactly like a later field failing after the scalar
	// UPDATE in Odoo.
	registry.GetMethodRegistry().Register("res.users", "orm010_write_then_fail",
		func(mctx context.Context, ids []int64, _ []interface{}, _ map[string]interface{}) (interface{}, error) {
			writePool := transactionTestPool(mctx, pool)
			if err := operations.Write(mctx, writePool, reg, nil, nil, "res.users", "res_users", ids,
				map[string]interface{}{"name": "After"}); err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("orm010: failing after the multi-id write")
		})

	stamp := time.Now().UnixNano()
	ids := make([]int64, 0, 2)
	for i := 0; i < 2; i++ {
		var id int64
		login := fmt.Sprintf("orm010_write_%d_%d", stamp, i)
		if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, active) VALUES ('Before', $1, TRUE) RETURNING id", login).Scan(&id); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		ids = append(ids, id)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", id) })
	}

	body, _ := json.Marshal(map[string]interface{}{"ids": ids, "args": []interface{}{}, "kwargs": map[string]interface{}{}})
	req := httptest.NewRequest("POST", "/api/v1/res.users/call_kw/orm010_write_then_fail", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from the failing method, got %d: %s", w.Code, w.Body.String())
	}
	var renamed int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE id = ANY($1) AND name = 'After'", ids).Scan(&renamed); err != nil {
		t.Fatalf("count renamed: %v", err)
	}
	if renamed != 0 {
		t.Fatalf("the failed multi-id write renamed %d of 2 users", renamed)
	}
}

// The positive control: a create that succeeds must actually commit, so the
// rollback above is not passing because the handler never writes.
func TestIntegration_RESTSuccessfulCreateCommits(t *testing.T) {
	router, pool, _ := newTransactionTestRouter(t)
	ctx := context.Background()
	login := fmt.Sprintf("orm010_ok_%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = $1", login) })

	body, _ := json.Marshal(map[string]interface{}{
		"name":     "Tx Ok",
		"login":    login,
		"password": "s3cret",
		"active":   true,
	})
	req := httptest.NewRequest("POST", "/api/v1/res.users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", login).Scan(&rows); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if rows != 1 {
		t.Fatalf("the successful create committed %d rows, want 1", rows)
	}
}

// importRequest builds the multipart POST the React client sends: a single
// "file" part carrying the CSV. The handler requires the .csv suffix.
func importRequest(t *testing.T, model, csvData string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "import.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write([]byte(csvData)); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest("POST", "/api/v1/"+model+"/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

type importResult struct {
	Model       string   `json:"model"`
	TotalRows   int      `json:"total_rows"`
	Imported    int      `json:"imported"`
	Failed      int      `json:"failed"`
	CreatedIDs  []int64  `json:"created_ids"`
	Errors      []string `json:"errors"`
	ParseErrors []string `json:"parse_errors"`
}

func decodeImportResult(t *testing.T, w *httptest.ResponseRecorder) importResult {
	t.Helper()
	var result importResult
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import result %q: %v", w.Body.String(), err)
	}
	return result
}

// A row that cannot be created must roll the successful rows back too, exactly
// like base_import.load(): the response reports every error and no created ids,
// and nothing reaches the database.
func TestIntegration_RESTImportRollsBackOnRowError(t *testing.T) {
	router, pool, _ := newTransactionTestRouter(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	goodLogin := fmt.Sprintf("orm010_import_good_%d", stamp)
	badLogin := fmt.Sprintf("orm010_import_bad_%d", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = ANY($1)", []string{goodLogin, badLogin})
	})

	// The second row omits the required name, so its INSERT violates the NOT NULL
	// constraint after the first row has already been inserted.
	csvData := "name,login,password\n" +
		"ORM010 Import Good," + goodLogin + ",s3cret\n" +
		"," + badLogin + ",s3cret\n"

	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, importRequest(t, "res.users", csvData))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 (a rolled-back import is not an HTTP error), got %d: %s", w.Code, w.Body.String())
	}
	result := decodeImportResult(t, w)
	if result.TotalRows != 2 {
		t.Fatalf("total_rows = %d, want 2", result.TotalRows)
	}
	if result.Imported != 0 {
		t.Fatalf("imported = %d, want 0 after a row error", result.Imported)
	}
	if result.Failed != 1 {
		t.Fatalf("failed = %d, want 1", result.Failed)
	}
	if len(result.CreatedIDs) != 0 {
		t.Fatalf("created_ids = %v, want none after rollback", result.CreatedIDs)
	}
	if len(result.Errors) == 0 {
		t.Fatalf("no row error was reported")
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = $1", goodLogin).Scan(&rows); err != nil {
		t.Fatalf("count imported users: %v", err)
	}
	if rows != 0 {
		t.Fatalf("the failed import left %d successful row(s) committed", rows)
	}
}

// Each row is isolated in a savepoint, so a database error on one row does not
// abort the outer transaction and later rows are still attempted -- the
// reference keeps validating every row before it decides to roll back.
func TestIntegration_RESTImportChecksLaterRowsAfterDatabaseError(t *testing.T) {
	router, pool, _ := newTransactionTestRouter(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	firstLogin := fmt.Sprintf("orm010_import_first_%d", stamp)
	lastLogin := fmt.Sprintf("orm010_import_last_%d", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = ANY($1)",
			[]string{firstLogin, lastLogin})
	})

	// The middle row omits login. res_users.login is NOT NULL and the model
	// registers no required constraint for it, so the INSERT raises a real
	// database error (SQLSTATE 23502) after row 1 was inserted and before row 3.
	// An aborted transaction would also fail row 3 with SQLSTATE 25P02, so
	// seeing exactly one error proves each row's savepoint kept the outer
	// transaction usable.
	csvData := "name,login,password\n" +
		"ORM010 First," + firstLogin + ",s3cret\n" +
		"ORM010 Missing,,s3cret\n" +
		"ORM010 Last," + lastLogin + ",s3cret\n"

	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, importRequest(t, "res.users", csvData))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	result := decodeImportResult(t, w)
	if result.Failed != 1 {
		t.Fatalf("failed = %d, want exactly 1 (later rows must still be checked; an aborted transaction would fail row 3 too): %v",
			result.Failed, result.Errors)
	}
	if result.Imported != 0 {
		t.Fatalf("imported = %d, want 0 after rollback", result.Imported)
	}
	var rows int
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM res_users WHERE login = ANY($1)", []string{firstLogin, lastLogin}).Scan(&rows); err != nil {
		t.Fatalf("count imported users: %v", err)
	}
	if rows != 0 {
		t.Fatalf("the failed import left %d committed row(s)", rows)
	}
}

// The positive control: when every row is valid the transaction commits and the
// created ids are reported.
func TestIntegration_RESTImportCommitsWhenAllRowsSucceed(t *testing.T) {
	router, pool, _ := newTransactionTestRouter(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	loginA := fmt.Sprintf("orm010_import_ok_a_%d", stamp)
	loginB := fmt.Sprintf("orm010_import_ok_b_%d", stamp)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = ANY($1)", []string{loginA, loginB})
	})

	csvData := "name,login,password\n" +
		"ORM010 Ok A," + loginA + ",s3cret\n" +
		"ORM010 Ok B," + loginB + ",s3cret\n"

	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, importRequest(t, "res.users", csvData))

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	result := decodeImportResult(t, w)
	if result.Imported != 2 {
		t.Fatalf("imported = %d, want 2: %v", result.Imported, result.Errors)
	}
	if result.Failed != 0 {
		t.Fatalf("failed = %d, want 0", result.Failed)
	}
	if len(result.CreatedIDs) != 2 {
		t.Fatalf("created_ids = %v, want 2 ids", result.CreatedIDs)
	}
	var rows int
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM res_users WHERE login = ANY($1)", []string{loginA, loginB}).Scan(&rows); err != nil {
		t.Fatalf("count imported users: %v", err)
	}
	if rows != 2 {
		t.Fatalf("the successful import committed %d rows, want 2", rows)
	}
}

// E2E-IMPORT-001c: a CSV value the handler cannot convert to its field type
// fails its whole ROW, exactly as base_import.load() treats an unusable cell.
// Before the fix the per-field loop appended the error to parse_errors, skipped
// the field and created the row without it, so two good rows plus one bad
// country_id answered HTTP 200 with imported=3 failed=0 and persisted all
// three rows. The first subtest FAILS without the fix (imported would be 3 and
// the good logins would exist); the second pins that all-valid input is
// unchanged.
func TestIntegration_RESTImportParseErrorFailsItsRow(t *testing.T) {
	// An integer-typed (many2one) field the CSV can name, without a matching
	// res_users column: neither valid row supplies a value, so the import's
	// INSERT never references it, and no read of the created rows happens.
	router, pool, _ := newTransactionTestRouter(t, map[string]*registry.Field{
		"country_id": registry.NewField("country_id", "many2one", "Country", false, false, false, "res.country", "", "", "", nil),
	})
	ctx := context.Background()

	t.Run("mixed_one_unparseable_field_rolls_back", func(t *testing.T) {
		stamp := time.Now().UnixNano()
		firstLogin := fmt.Sprintf("orm010_import_parse_first_%d", stamp)
		badLogin := fmt.Sprintf("orm010_import_parse_bad_%d", stamp)
		lastLogin := fmt.Sprintf("orm010_import_parse_last_%d", stamp)
		logins := []string{firstLogin, badLogin, lastLogin}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = ANY($1)", logins)
		})

		csvData := "name,login,password,country_id\n" +
			"ORM010 Parse First," + firstLogin + ",s3cret,\n" +
			"ORM010 Parse Bad," + badLogin + ",s3cret,ZZZIMPNOPE\n" +
			"ORM010 Parse Last," + lastLogin + ",s3cret,\n"

		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, importRequest(t, "res.users", csvData))

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 (a rolled-back import is not an HTTP error), got %d: %s", w.Code, w.Body.String())
		}
		result := decodeImportResult(t, w)
		if result.TotalRows != 3 {
			t.Fatalf("total_rows = %d, want 3", result.TotalRows)
		}
		if result.Imported != 0 {
			t.Fatalf("imported = %d, want 0: an unparseable field must fail its row and roll the import back: %v",
				result.Imported, result.Errors)
		}
		if result.Failed != 1 {
			t.Fatalf("failed = %d, want 1 for the single unparseable row: %v", result.Failed, result.Errors)
		}
		if len(result.CreatedIDs) != 0 {
			t.Fatalf("created_ids = %v, want none after rollback", result.CreatedIDs)
		}
		if len(result.ParseErrors) == 0 {
			t.Fatalf("no parse_errors reported for the unparseable country_id")
		}
		if !strings.Contains(strings.Join(result.ParseErrors, " "), "country_id") {
			t.Fatalf("parse_errors %v do not name country_id", result.ParseErrors)
		}
		if result.Failed == 0 {
			t.Fatalf("response reported failed=0 with parse_errors %v", result.ParseErrors)
		}

		var rows int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = ANY($1)", logins).Scan(&rows); err != nil {
			t.Fatalf("count imported users: %v", err)
		}
		if rows != 0 {
			t.Fatalf("the rejected import committed %d of the three rows", rows)
		}
	})

	t.Run("all_valid_still_imports_every_row", func(t *testing.T) {
		stamp := time.Now().UnixNano()
		loginA := fmt.Sprintf("orm010_import_parse_ok_a_%d", stamp)
		loginB := fmt.Sprintf("orm010_import_parse_ok_b_%d", stamp)
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE login = ANY($1)", []string{loginA, loginB})
		})

		csvData := "name,login,password,country_id\n" +
			"ORM010 Parse Ok A," + loginA + ",s3cret,\n" +
			"ORM010 Parse Ok B," + loginB + ",s3cret,\n"

		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, importRequest(t, "res.users", csvData))

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		result := decodeImportResult(t, w)
		if result.Imported != 2 || result.Failed != 0 || len(result.CreatedIDs) != 2 {
			t.Fatalf("all-valid import changed: imported=%d failed=%d created_ids=%v errors=%v",
				result.Imported, result.Failed, result.CreatedIDs, result.Errors)
		}
		if result.TotalRows != 2 {
			t.Fatalf("total_rows = %d, want 2", result.TotalRows)
		}
		var rows int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM res_users WHERE login = ANY($1)",
			[]string{loginA, loginB}).Scan(&rows); err != nil {
			t.Fatalf("count imported users: %v", err)
		}
		if rows != 2 {
			t.Fatalf("the successful import committed %d rows, want 2", rows)
		}
	})
}
