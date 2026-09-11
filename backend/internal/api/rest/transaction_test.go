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
func newTransactionTestRouter(t *testing.T) (*Router, *db.Pool, *registry.Registry) {
	t.Helper()
	pool := testutil.SharedTestDB(t)

	reg := registry.NewRegistry()
	for _, model := range []*registry.Model{
		registry.NewModel("res.groups", "res_groups", "Groups", "", map[string]*registry.Field{
			"name": registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		}),
		registry.NewModel("res.users", "res_users", "Users", "", map[string]*registry.Field{
			"name":     registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"login":    registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
			"password": registry.NewField("password", "char", "Password", false, false, false, "", "", "", "", nil),
			"active":   registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
			"groups_id": registry.NewField("groups_id", "many2many", "Groups", false, false, false, "res.groups", "", "", "", nil).
				SetRelationTable("res_groups_users_rel", "uid", "gid"),
		}),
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
