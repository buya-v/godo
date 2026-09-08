package rest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/buya-v/godo/internal/security"
	"github.com/gin-gonic/gin"
)

// newActionSecurityEngine builds a Gin engine that injects a live security
// service and an explicit caller identity so that checkPermission follows the
// real ACL path instead of the test-mode bypass.
func newActionSecurityEngine(t *testing.T, service *security.Service, userID int64, superuser bool) *gin.Engine {
	t.Helper()
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("uid", userID)
		ctx := c.Request.Context()
		ctx = security.WithSecurityService(ctx, service)
		ctx = security.WithUserID(ctx, userID)
		if superuser {
			ctx = security.WithSuperuser(ctx, true)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	return engine
}

func TestActionRoutesRequireModelReadPermission(t *testing.T) {
	base, pool := setupTestRouter(t)
	ctx := context.Background()

	// Create a non-superuser principal with no ACL grants.
	var userID int64
	login := uniqueLogin("actlimited")
	err := pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, is_superuser)
		VALUES ($1, $2, $3, $4, TRUE, FALSE) RETURNING id
	`, "Limited Action User", login, login+"@test.com", "x").Scan(&userID)
	if err != nil {
		t.Fatalf("failed to create limited user: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM res_users WHERE id = $1", userID)

	// Seed a window action so the superuser path can read it back.
	var actionID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO ir_actions_act_window (name, res_model, view_mode)
		VALUES ($1, $2, $3) RETURNING id
	`, "Test Window Action", "res.partner", "tree,form").Scan(&actionID)
	if err != nil {
		t.Fatalf("failed to seed window action: %v", err)
	}
	defer pool.Exec(ctx, "DELETE FROM ir_actions_act_window WHERE id = $1", actionID)

	service := security.NewService(pool)

	limited := newActionSecurityEngine(t, service, userID, false)
	limitedRouter := NewRouter(limited, pool, base.registry)
	limitedRouter.SetupRoutes()

	super := newActionSecurityEngine(t, service, 1, true)
	superRouter := NewRouter(super, pool, base.registry)
	superRouter.SetupRoutes()

	cases := []struct {
		name       string
		actionType string
		actionID   int64
		want       int
	}{
		{"limited window denied", "window", actionID, http.StatusForbidden},
		{"limited server denied", "server", actionID, http.StatusForbidden},
		{"limited url denied", "url", actionID, http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := fmt.Sprintf("/api/v1/actions/%s/%d", tc.actionType, tc.actionID)
			resp := httptest.NewRecorder()
			limited.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
			if resp.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, resp.Code, resp.Body.String())
			}
		})
	}

	t.Run("superuser window allowed", func(t *testing.T) {
		path := "/api/v1/actions/window/" + strconv.FormatInt(actionID, 10)
		resp := httptest.NewRecorder()
		super.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		if resp.Code != http.StatusOK {
			t.Fatalf("expected superuser window action to return 200, got %d: %s", resp.Code, resp.Body.String())
		}
	})
}
