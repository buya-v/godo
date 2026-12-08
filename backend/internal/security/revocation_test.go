package security_test

// Revocation of rights and sessions without a restart (security-and-base G2).
//
// Group membership and the user record (superuser flag, default company,
// language) used to be cached per process for the life of the process, and a
// JWT stayed valid for 24 hours whatever happened to its user. These tests
// drive the production middleware chain (OptionalAuthMiddleware, then
// SecurityMiddleware) with real tokens from the login handler, change the
// user through the real write paths, and measure what the next request gets.
//
// External test package: it drives the middleware and the ORM, both of which
// import security.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/api/rest"
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"

	// Registers res.users (groups_id, is_superuser, active ...) in the global
	// model registry, so the ORM writes below run against the real model.
	_ "github.com/buya-v/godo/modules/base/models"
)

var revocationCounter int64

func revocationSuffix() string {
	return fmt.Sprintf("%d_%d", time.Now().UnixNano(), atomic.AddInt64(&revocationCounter, 1))
}

// randomPassword returns a fresh per-test credential: no fixed password exists
// anywhere in these tests.
func randomPassword(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random password: %v", err)
	}
	return hex.EncodeToString(b)
}

type revocationUser struct {
	id       int64
	login    string
	password string
}

// createRevocationUser inserts an active user with a hashed random password,
// optionally superuser, member of the given groups.
func createRevocationUser(t *testing.T, pool *db.Pool, superuser bool, groupIDs ...int64) revocationUser {
	t.Helper()
	ctx := context.Background()
	u := revocationUser{login: "t7_" + revocationSuffix(), password: randomPassword(t)}
	hashed, err := auth.HashPassword(u.password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO res_users (name, login, password, active, is_superuser, company_id)
		 VALUES ($1, $2, $3, true, $4, 1) RETURNING id`,
		"T7 "+u.login, u.login, hashed, superuser).Scan(&u.id); err != nil {
		t.Fatalf("create user: %v", err)
	}
	for _, gid := range groupIDs {
		if _, err := pool.Exec(ctx, `INSERT INTO res_groups_users_rel (uid, gid) VALUES ($1, $2)`, u.id, gid); err != nil {
			t.Fatalf("add user to group: %v", err)
		}
	}
	t.Cleanup(func() {
		clean := context.Background()
		_, _ = pool.Exec(clean, `DELETE FROM res_groups_users_rel WHERE uid = $1`, u.id)
		_, _ = pool.Exec(clean, `DELETE FROM res_users_company_rel WHERE user_id = $1`, u.id)
		_, _ = pool.Exec(clean, `DELETE FROM res_users WHERE id = $1`, u.id)
	})
	return u
}

func createRevocationGroup(t *testing.T, pool *db.Pool) (int64, string) {
	t.Helper()
	name := "T7 group " + revocationSuffix()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO res_groups (name) VALUES ($1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatalf("create group: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM res_groups WHERE id = $1`, id)
	})
	return id, name
}

// newRevocationEngine builds the production chain for one server process:
// one security Service (its own caches), the auth middlewares, the login and
// logout handlers, the REST router, and /probe, which reports the identity the
// middleware built. /probe answers 403 to an anonymous caller, so a 401 can
// only come from the middleware chain.
func newRevocationEngine(t *testing.T, svc *security.Service, pool *db.Pool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.OptionalAuthMiddleware())
	engine.Use(middleware.SecurityMiddleware(svc, pool))
	engine.POST("/auth/login", middleware.LoginHandler(pool, nil))
	engine.POST("/auth/logout", middleware.LogoutHandler(svc, nil))
	engine.GET("/probe", func(c *gin.Context) {
		ctx := c.Request.Context()
		uid, _ := security.GetUserID(ctx)
		if uid <= 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "anonymous"})
			return
		}
		groups, _ := security.GetUserGroups(ctx)
		c.JSON(http.StatusOK, gin.H{"uid": uid, "groups": groups, "superuser": security.IsSuperuser(ctx)})
	})
	rest.NewRouter(engine, pool, registry.GetRegistry()).SetupRoutes()
	return engine
}

type probeResult struct {
	status    int
	groups    []string
	superuser bool
	body      string
}

func doRequest(engine *gin.Engine, method, path, token string, body interface{}) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	return resp
}

func loginToken(t *testing.T, engine *gin.Engine, u revocationUser) string {
	t.Helper()
	resp := doRequest(engine, http.MethodPost, "/auth/login", "", map[string]string{"login": u.login, "password": u.password})
	if resp.Code != http.StatusOK {
		t.Fatalf("login %s: status %d: %s", u.login, resp.Code, resp.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil || out.Token == "" {
		t.Fatalf("login %s: no token in %s (%v)", u.login, resp.Body.String(), err)
	}
	return out.Token
}

func probe(t *testing.T, engine *gin.Engine, token string) probeResult {
	t.Helper()
	resp := doRequest(engine, http.MethodGet, "/probe", token, nil)
	res := probeResult{status: resp.Code, body: resp.Body.String()}
	if resp.Code == http.StatusOK {
		var out struct {
			Groups    []string `json:"groups"`
			Superuser bool     `json:"superuser"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode probe: %v", err)
		}
		res.groups, res.superuser = out.Groups, out.Superuser
	}
	return res
}

func hasGroup(groups []string, name string) bool {
	for _, g := range groups {
		if g == name {
			return true
		}
	}
	return false
}

func superuserCtx(svc *security.Service) context.Context {
	ctx := security.WithSecurityService(context.Background(), svc)
	return security.WithSuperuser(security.WithUserID(ctx, 1), true)
}

func TestRemovedGroupTakesEffectWithoutRestart(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	removals := []struct {
		name   string
		remove func(t *testing.T, svc *security.Service, engine *gin.Engine, userID int64)
	}{
		{
			// JSON-RPC write and every other ORM caller: the many2many path.
			name: "orm_many2many_write",
			remove: func(t *testing.T, svc *security.Service, _ *gin.Engine, userID int64) {
				if err := operations.Write(superuserCtx(svc), pool, reg, nil, nil, "res.users", "res_users", []int64{userID},
					map[string]interface{}{"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{}}}}); err != nil {
					t.Fatalf("ORM write groups_id: %v", err)
				}
			},
		},
		{
			// The user form: PUT /api/v1/res.users/:id, whose groups_id is
			// written by the REST layer's own res_groups_users_rel code.
			name: "rest_update",
			remove: func(t *testing.T, _ *security.Service, engine *gin.Engine, userID int64) {
				admin := createRevocationUser(t, pool, true)
				adminToken := loginToken(t, engine, admin)
				resp := doRequest(engine, http.MethodPut, fmt.Sprintf("/api/v1/res.users/%d", userID), adminToken,
					map[string]interface{}{"name": "T7 renamed", "groups_id": []int64{}})
				if resp.Code != http.StatusOK {
					t.Fatalf("REST update groups_id: status %d: %s", resp.Code, resp.Body.String())
				}
			},
		},
	}

	for _, tc := range removals {
		t.Run(tc.name, func(t *testing.T) {
			svc := security.NewService(pool)
			engine := newRevocationEngine(t, svc, pool)
			groupID, groupName := createRevocationGroup(t, pool)
			user := createRevocationUser(t, pool, false, groupID)

			token := loginToken(t, engine, user)
			before := probe(t, engine, token)
			if before.status != http.StatusOK || !hasGroup(before.groups, groupName) {
				t.Fatalf("before removal: status %d groups %v, want 200 with %q (%s)", before.status, before.groups, groupName, before.body)
			}

			tc.remove(t, svc, engine, user.id)

			if after := probe(t, engine, token); after.status != http.StatusUnauthorized {
				t.Errorf("token issued before the group removal: status %d groups %v, want 401", after.status, after.groups)
			}
			fresh := probe(t, engine, loginToken(t, engine, user))
			if fresh.status != http.StatusOK {
				t.Fatalf("fresh login after removal: status %d (%s)", fresh.status, fresh.body)
			}
			if hasGroup(fresh.groups, groupName) {
				t.Errorf("after removal the same process still grants %q: groups %v", groupName, fresh.groups)
			}
		})
	}
}

func TestSuperuserDemotionTakesEffectWithoutRestart(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	svc := security.NewService(pool)
	engine := newRevocationEngine(t, svc, pool)
	user := createRevocationUser(t, pool, true)

	token := loginToken(t, engine, user)
	if before := probe(t, engine, token); before.status != http.StatusOK || !before.superuser {
		t.Fatalf("before demotion: status %d superuser %v, want 200 superuser (%s)", before.status, before.superuser, before.body)
	}

	if err := operations.Write(superuserCtx(svc), pool, reg, nil, nil, "res.users", "res_users", []int64{user.id},
		map[string]interface{}{"is_superuser": false}); err != nil {
		t.Fatalf("demote: %v", err)
	}

	if after := probe(t, engine, token); after.status != http.StatusUnauthorized {
		t.Errorf("token issued before demotion: status %d superuser %v, want 401", after.status, after.superuser)
	}
	fresh := probe(t, engine, loginToken(t, engine, user))
	if fresh.status != http.StatusOK {
		t.Fatalf("fresh login after demotion: status %d (%s)", fresh.status, fresh.body)
	}
	if fresh.superuser {
		t.Error("demoted user is still superuser in the same process")
	}
}

func TestArchivedUserTokenRejected(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	archivals := []struct {
		name    string
		archive func(t *testing.T, svc *security.Service, userID int64)
	}{
		{"orm_write", func(t *testing.T, svc *security.Service, userID int64) {
			if err := operations.Write(superuserCtx(svc), pool, reg, nil, nil, "res.users", "res_users", []int64{userID},
				map[string]interface{}{"active": false}); err != nil {
				t.Fatalf("archive: %v", err)
			}
		}},
		// No version bump at all: the per-request read of active alone
		// rejects the token.
		{"raw_sql", func(t *testing.T, _ *security.Service, userID int64) {
			if _, err := pool.Exec(context.Background(), `UPDATE res_users SET active = false WHERE id = $1`, userID); err != nil {
				t.Fatalf("archive: %v", err)
			}
		}},
	}
	for _, tc := range archivals {
		t.Run(tc.name, func(t *testing.T) {
			svc := security.NewService(pool)
			engine := newRevocationEngine(t, svc, pool)
			user := createRevocationUser(t, pool, false)
			token := loginToken(t, engine, user)
			if before := probe(t, engine, token); before.status != http.StatusOK {
				t.Fatalf("before archive: status %d (%s)", before.status, before.body)
			}
			tc.archive(t, svc, user.id)
			if after := probe(t, engine, token); after.status != http.StatusUnauthorized {
				t.Errorf("archived user's token: status %d, want 401 (%s)", after.status, after.body)
			}
		})
	}
}

func TestLogoutRevokesToken(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	svc := security.NewService(pool)
	engine := newRevocationEngine(t, svc, pool)
	user := createRevocationUser(t, pool, false)

	token := loginToken(t, engine, user)
	if before := probe(t, engine, token); before.status != http.StatusOK {
		t.Fatalf("before logout: status %d (%s)", before.status, before.body)
	}
	if resp := doRequest(engine, http.MethodPost, "/auth/logout", token, nil); resp.Code != http.StatusOK {
		t.Fatalf("logout: status %d (%s)", resp.Code, resp.Body.String())
	}
	if after := probe(t, engine, token); after.status != http.StatusUnauthorized {
		t.Errorf("token captured before logout: status %d, want 401", after.status)
	}
	// Logging in again issues a token at the new version, which works.
	if fresh := probe(t, engine, loginToken(t, engine, user)); fresh.status != http.StatusOK {
		t.Errorf("fresh login after logout: status %d (%s)", fresh.status, fresh.body)
	}
}

func TestSecurityVersionInvalidatesSecondServiceInstance(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	// Two server processes: each has its own Service and its own caches.
	svcA, svcB := security.NewService(pool), security.NewService(pool)
	engineA, engineB := newRevocationEngine(t, svcA, pool), newRevocationEngine(t, svcB, pool)
	groupID, groupName := createRevocationGroup(t, pool)
	user := createRevocationUser(t, pool, false, groupID)

	token := loginToken(t, engineA, user)
	// Warm B's caches with the membership.
	if warm := probe(t, engineB, token); warm.status != http.StatusOK || !hasGroup(warm.groups, groupName) {
		t.Fatalf("warm B: status %d groups %v (%s)", warm.status, warm.groups, warm.body)
	}

	// The write is handled by process A.
	if err := operations.Write(superuserCtx(svcA), pool, reg, nil, nil, "res.users", "res_users", []int64{user.id},
		map[string]interface{}{"groups_id": []interface{}{[]interface{}{6, 0, []interface{}{}}}}); err != nil {
		t.Fatalf("remove group via A: %v", err)
	}

	if stale := probe(t, engineB, token); stale.status != http.StatusUnauthorized {
		t.Errorf("B with the pre-change token: status %d groups %v, want 401", stale.status, stale.groups)
	}
	fresh := probe(t, engineB, loginToken(t, engineA, user))
	if fresh.status != http.StatusOK {
		t.Fatalf("B with a fresh token: status %d (%s)", fresh.status, fresh.body)
	}
	if hasGroup(fresh.groups, groupName) {
		t.Errorf("process B still serves the removed group from its cache: groups %v", fresh.groups)
	}
}

// TestUnchangedRightsFieldsDoNotRevokeSession: a save that sends rights
// fields with their stored values (the user form always sends active) must not
// log the user out. Only a real change revokes.
func TestUnchangedRightsFieldsDoNotRevokeSession(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	svc := security.NewService(pool)
	engine := newRevocationEngine(t, svc, pool)
	groupID, groupName := createRevocationGroup(t, pool)
	user := createRevocationUser(t, pool, false, groupID)
	admin := createRevocationUser(t, pool, true)
	adminToken := loginToken(t, engine, admin)

	token := loginToken(t, engine, user)
	if before := probe(t, engine, token); before.status != http.StatusOK {
		t.Fatalf("before: status %d (%s)", before.status, before.body)
	}

	unchanged := []struct {
		name  string
		write func(t *testing.T)
	}{
		{"orm_same_values", func(t *testing.T) {
			if err := operations.Write(superuserCtx(svc), pool, reg, nil, nil, "res.users", "res_users", []int64{user.id},
				map[string]interface{}{
					"active":       true,
					"is_superuser": false,
					"company_id":   int64(1),
					"groups_id":    []interface{}{[]interface{}{6, 0, []interface{}{groupID}}},
				}); err != nil {
				t.Fatalf("ORM write: %v", err)
			}
		}},
		{"rest_user_form_save", func(t *testing.T) {
			resp := doRequest(engine, http.MethodPut, fmt.Sprintf("/api/v1/res.users/%d", user.id), adminToken,
				map[string]interface{}{"name": "T7 renamed", "active": true, "company_id": 1, "groups_id": []int64{groupID}})
			if resp.Code != http.StatusOK {
				t.Fatalf("REST update: status %d: %s", resp.Code, resp.Body.String())
			}
		}},
		{"set_same_organisations", func(t *testing.T) {
			if _, err := pool.Exec(context.Background(),
				`INSERT INTO res_users_company_rel (user_id, company_id) VALUES ($1, 1) ON CONFLICT DO NOTHING`, user.id); err != nil {
				t.Fatalf("seed membership: %v", err)
			}
			if err := svc.SetUserOrganisations(context.Background(), user.id, []int64{1}); err != nil {
				t.Fatalf("SetUserOrganisations: %v", err)
			}
		}},
	}
	for _, tc := range unchanged {
		t.Run(tc.name, func(t *testing.T) {
			tc.write(t)
			if after := probe(t, engine, token); after.status != http.StatusOK || !hasGroup(after.groups, groupName) {
				t.Errorf("a write that changed no rights revoked the session: status %d groups %v (%s)", after.status, after.groups, after.body)
			}
		})
	}

	// A real change still revokes.
	if err := operations.Write(superuserCtx(svc), pool, reg, nil, nil, "res.users", "res_users", []int64{user.id},
		map[string]interface{}{"active": true, "groups_id": []interface{}{[]interface{}{3, groupID}}}); err != nil {
		t.Fatalf("remove group: %v", err)
	}
	if after := probe(t, engine, token); after.status != http.StatusUnauthorized {
		t.Errorf("after a real group removal: status %d, want 401", after.status)
	}
}
