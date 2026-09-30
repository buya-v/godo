package middleware

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"
)

func testUniqueLogin(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// runSecurityMiddleware executes the SecurityMiddleware with the given user
// identity and returns the ORM environment it constructed.
func runSecurityMiddleware(t *testing.T, service *security.Service, pool *db.Pool, userID int64, query string) *env.Environment {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", userID)
		c.Next()
	})
	engine.Use(SecurityMiddleware(service, pool))

	var captured *env.Environment
	engine.GET("/_env", func(c *gin.Context) {
		if e, ok := env.FromContext(c.Request.Context()); ok {
			captured = e
		}
		c.Status(http.StatusNoContent)
	})

	path := "/_env"
	if query != "" {
		path += "?" + query
	}
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
	if resp.Code != http.StatusNoContent {
		t.Fatalf("unexpected status %d: %s", resp.Code, resp.Body.String())
	}
	if captured == nil {
		t.Fatal("expected an environment to be attached to the request")
	}
	return captured
}

func TestSecurityMiddlewareSeedsEnvironmentIdentity(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	service := security.NewService(pool)

	var companyA, companyB int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", testUniqueLogin("co_a")).Scan(&companyA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", testUniqueLogin("co_b")).Scan(&companyB); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_company WHERE id IN ($1,$2)", companyA, companyB)

	var regularUser, superUser int64
	if err := pool.QueryRow(ctx,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,$3,TRUE,FALSE,$4,'fr_FR','Asia/Tokyo') RETURNING id",
		"Regular Env User", testUniqueLogin("env_reg"), "x", companyA).Scan(&regularUser); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id, lang, tz) VALUES ($1,$2,$3,TRUE,TRUE,$4,'en_US','America/New_York') RETURNING id",
		"Super Env User", testUniqueLogin("env_su"), "x", companyA).Scan(&superUser); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_users WHERE id IN ($1,$2)", regularUser, superUser)

	if err := service.SetUserOrganisations(ctx, regularUser, []int64{companyA}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetUserOrganisations(ctx, superUser, []int64{companyA}); err != nil {
		t.Fatal(err)
	}

	// Regular user: identity and membership are reflected in the environment.
	regularEnv := runSecurityMiddleware(t, service, pool, regularUser, "")
	if regularEnv.UID() != regularUser {
		t.Errorf("regular uid = %d, want %d", regularEnv.UID(), regularUser)
	}
	if regularEnv.Organisation() != companyA {
		t.Errorf("regular company = %d, want %d", regularEnv.Organisation(), companyA)
	}
	if regularEnv.Lang() != "fr_FR" {
		t.Errorf("regular lang = %s, want fr_FR", regularEnv.Lang())
	}
	if regularEnv.Tz() != "Asia/Tokyo" {
		t.Errorf("regular tz = %s, want Asia/Tokyo", regularEnv.Tz())
	}
	if regularEnv.IsSuperuser() {
		t.Error("regular user should not be superuser")
	}
	if companies := regularEnv.Organisations(); len(companies) != 1 || companies[0] != companyA {
		t.Errorf("regular allowed companies = %v, want [%d]", companies, companyA)
	}

	// Regular user requesting a company they are not a member of is rejected.
	deniedEnv := runSecurityMiddleware(t, service, pool, regularUser, fmt.Sprintf("company_id=%d", companyB))
	if deniedEnv.Organisation() != companyA {
		t.Errorf("unauthorized company override should fall back, got %d want %d", deniedEnv.Organisation(), companyA)
	}

	// A malformed company_id must not drop the company scope: like a rejected
	// override, it falls back to the caller's default company.
	malformedEnv := runSecurityMiddleware(t, service, pool, regularUser, "company_id=not-a-number")
	if malformedEnv.Organisation() != companyA {
		t.Errorf("malformed company override should fall back to default, got %d want %d", malformedEnv.Organisation(), companyA)
	}

	// Regular user timezone can be overridden via query parameter.
	tzOverrideEnv := runSecurityMiddleware(t, service, pool, regularUser, "tz=Europe/Paris")
	if tzOverrideEnv.Tz() != "Europe/Paris" {
		t.Errorf("regular tz override = %s, want Europe/Paris", tzOverrideEnv.Tz())
	}

	// Superuser: superuser mode is reflected in the environment and company
	// overrides are permitted.
	superEnv := runSecurityMiddleware(t, service, pool, superUser, "")
	if !superEnv.IsSuperuser() {
		t.Error("superuser should be reflected in the environment")
	}
	if superEnv.Tz() != "America/New_York" {
		t.Errorf("superuser tz = %s, want America/New_York", superEnv.Tz())
	}
	if companies := superEnv.Organisations(); len(companies) != 1 || companies[0] != companyA {
		t.Errorf("superuser allowed companies = %v, want [%d]", companies, companyA)
	}

	superOverrideEnv := runSecurityMiddleware(t, service, pool, superUser, fmt.Sprintf("company_id=%d", companyB))
	if superOverrideEnv.Organisation() != companyB {
		t.Errorf("superuser company override = %d, want %d", superOverrideEnv.Organisation(), companyB)
	}
}

// TestSecurityMiddlewareFailsClosedWhenUserInfoUnavailable verifies that a
// failed identity lookup does not degrade into an unscoped environment. When
// GetUserInfo errors the middleware cannot know the default company, so it must
// abort rather than attach an environment that would let the request read every
// company's records.
func TestSecurityMiddlewareFailsClosedWhenUserInfoUnavailable(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()
	service := security.NewService(pool)

	var companyA int64
	if err := pool.QueryRow(ctx, "INSERT INTO res_company (name, active) VALUES ($1, TRUE) RETURNING id", testUniqueLogin("co_fc")).Scan(&companyA); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_company WHERE id = $1", companyA)

	var user int64
	if err := pool.QueryRow(ctx,
		"INSERT INTO res_users (name, login, password, active, is_superuser, company_id) VALUES ($1,$2,$3,TRUE,FALSE,$4) RETURNING id",
		"Fail Closed User", testUniqueLogin("fc_user"), "x", companyA).Scan(&user); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", user)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", user)
		c.Next()
	})
	engine.Use(SecurityMiddleware(service, pool))

	reachedHandler := false
	engine.GET("/_env", func(c *gin.Context) {
		reachedHandler = true
		c.Status(http.StatusNoContent)
	})

	// A canceled request context makes GetUserInfo fail, simulating the
	// transient database error seen under parallel load.
	reqCtx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/_env", nil).WithContext(reqCtx)
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)

	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when identity lookup fails, got %d", resp.Code)
	}
	if reachedHandler {
		t.Error("handler must not run when identity lookup fails")
	}
}
