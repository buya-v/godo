package rest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/security"
	"github.com/gin-gonic/gin"
)

func TestUserMembershipsRequireAuthentication(t *testing.T) {
	router, _ := setupTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/user-memberships/user/1", nil)
	resp := httptest.NewRecorder()
	router.engine.ServeHTTP(resp, req)
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthenticated membership request to return 401, got %d: %s", resp.Code, resp.Body.String())
	}
}

func TestUserMembershipsAdminListAndSet(t *testing.T) {
	base, pool := setupTestRouter(t)
	var adminID, companyID int64
	if err := pool.QueryRow(context.Background(), "SELECT id FROM res_users WHERE is_superuser = TRUE ORDER BY id LIMIT 1").Scan(&adminID); err != nil {
		t.Skipf("no superuser fixture: %v", err)
	}
	if err := pool.QueryRow(context.Background(), "SELECT id FROM res_company WHERE active = TRUE ORDER BY id LIMIT 1").Scan(&companyID); err != nil {
		t.Skipf("no company fixture: %v", err)
	}
	engine := gin.New()
	service := security.NewService(pool)
	if _, err := service.GetUserInfo(context.Background(), adminID); err != nil {
		t.Fatalf("failed to preload user info cache: %v", err)
	}
	engine.Use(func(c *gin.Context) {
		c.Set("uid", adminID)
		c.Request = c.Request.WithContext(security.WithSecurityService(c.Request.Context(), service))
		c.Next()
	})
	router := NewRouter(engine, pool, base.registry)
	router.SetupRoutes()
	path := "/api/v1/user-memberships/user/" + strconv.FormatInt(adminID, 10)
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("admin list returned %d: %s", resp.Code, resp.Body.String())
	}
	body := strings.NewReader(`{"company_ids":[` + strconv.FormatInt(companyID, 10) + `]}`)
	resp = httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodPut, path, body))
	if resp.Code != http.StatusOK {
		t.Fatalf("admin set returned %d: %s", resp.Code, resp.Body.String())
	}
	info, err := service.GetUserInfo(context.Background(), adminID)
	if err != nil || info.OrganisationID != companyID {
		t.Fatalf("user info cache was not invalidated: err=%v info=%+v", err, info)
	}
	invalid := strings.NewReader(`{"company_ids":[999999999]}`)
	resp = httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodPut, path, invalid))
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("invalid company set returned %d: %s", resp.Code, resp.Body.String())
	}
	resp = httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), strconv.FormatInt(companyID, 10)) {
		t.Fatalf("invalid update altered existing membership: %d %s", resp.Code, resp.Body.String())
	}
}

// newMembershipsEngine injects a caller identity (uid) plus the security
// service into the request context, mirroring the context shape produced by
// OptionalAuthMiddleware + SecurityMiddleware on the live server. Anonymous
// callers are represented as uid 0, exactly as OptionalAuthMiddleware does.
func newMembershipsEngine(t *testing.T, base *Router, pool *db.Pool, uid int64) *gin.Engine {
	t.Helper()
	service := security.NewService(pool)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", uid)
		c.Request = c.Request.WithContext(security.WithSecurityService(c.Request.Context(), service))
		c.Next()
	})
	router := NewRouter(engine, pool, base.registry)
	router.SetupRoutes()
	return engine
}

func TestUserMembershipsDenyNonSuperuser(t *testing.T) {
	base, pool := setupTestRouter(t)
	ctx := context.Background()

	var adminID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM res_users WHERE is_superuser = TRUE ORDER BY id LIMIT 1").Scan(&adminID); err != nil {
		t.Skipf("no superuser fixture: %v", err)
	}

	// A real, authenticated, non-superuser principal.
	login := uniqueLogin("memberdeny")
	var callerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, is_superuser)
		VALUES ($1, $2, $3, $4, TRUE, FALSE) RETURNING id
	`, "Membership Denied User", login, login+"@test.com", "x").Scan(&callerID); err != nil {
		t.Fatalf("failed to create non-superuser: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", callerID)

	engine := newMembershipsEngine(t, base, pool, callerID)
	target := "/api/v1/user-memberships/user/" + strconv.FormatInt(adminID, 10)

	// A non-superuser must not be able to inspect another user's memberships.
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, target, nil))
	if resp.Code != http.StatusForbidden {
		t.Fatalf("non-superuser GET returned %d, want 403: %s", resp.Code, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "ACCESS_DENIED") {
		t.Fatalf("non-superuser GET body missing ACCESS_DENIED code: %s", resp.Body.String())
	}

	// A non-superuser must not be able to mutate another user's memberships.
	body := strings.NewReader(`{"company_ids":[]}`)
	resp = httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodPut, target, body))
	if resp.Code != http.StatusForbidden {
		t.Fatalf("non-superuser PUT returned %d, want 403: %s", resp.Code, resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "ACCESS_DENIED") {
		t.Fatalf("non-superuser PUT body missing ACCESS_DENIED code: %s", resp.Body.String())
	}

	// Control: the endpoint still serves superusers after the denied calls.
	engineSuper := newMembershipsEngine(t, base, pool, adminID)
	resp = httptest.NewRecorder()
	engineSuper.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, target, nil))
	if resp.Code != http.StatusOK {
		t.Fatalf("superuser control GET returned %d: %s", resp.Code, resp.Body.String())
	}
}

func TestUserMembershipsDenyAnonymous(t *testing.T) {
	base, pool := setupTestRouter(t)
	ctx := context.Background()

	var adminID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM res_users WHERE is_superuser = TRUE ORDER BY id LIMIT 1").Scan(&adminID); err != nil {
		t.Skipf("no superuser fixture: %v", err)
	}

	// uid 0 mirrors OptionalAuthMiddleware for requests without a valid token.
	engine := newMembershipsEngine(t, base, pool, 0)
	target := "/api/v1/user-memberships/user/" + strconv.FormatInt(adminID, 10)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		var body io.Reader
		if method == http.MethodPut {
			body = strings.NewReader(`{"company_ids":[]}`)
		}
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, httptest.NewRequest(method, target, body))
		if resp.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s returned %d, want 401: %s", method, resp.Code, resp.Body.String())
		}
		if !strings.Contains(resp.Body.String(), "AUTH_REQUIRED") {
			t.Fatalf("anonymous %s body missing AUTH_REQUIRED code: %s", method, resp.Body.String())
		}
	}
}

func TestCompanyMembershipIsolation(t *testing.T) {
	_, pool := setupTestRouter(t)
	ctx := context.Background()
	_, _ = pool.Exec(ctx, "ALTER TABLE res_users ADD COLUMN IF NOT EXISTS company_id INTEGER")
	var companyA, companyB, userID int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "Membership A").Scan(&companyA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", "Membership B").Scan(&companyB); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_company WHERE id IN ($1,$2)", companyA, companyB)
	if err := pool.QueryRow(ctx, "INSERT INTO res_users (name, login, password, active, is_superuser, company_id) VALUES ($1,$2,$3,TRUE,FALSE,$4) RETURNING id", "Membership User", "membership_user_test", "x", companyA).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", userID)
	service := security.NewService(pool)
	if err := service.SetUserOrganisations(ctx, userID, []int64{companyA}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := service.CanAccessOrganisation(ctx, userID, companyA); err != nil || !allowed {
		t.Fatalf("expected allowed company access, allowed=%v err=%v", allowed, err)
	}
	if allowed, err := service.CanAccessOrganisation(ctx, userID, companyB); err != nil || allowed {
		t.Fatalf("expected denied company access, allowed=%v err=%v", allowed, err)
	}
}
