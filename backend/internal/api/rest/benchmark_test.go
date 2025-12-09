package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/odoo-core/platform/internal/auth"
	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/constraint"
	"github.com/odoo-core/platform/internal/orm/operations"
	"github.com/odoo-core/platform/internal/orm/registry"
	"github.com/odoo-core/platform/internal/security"
	"github.com/odoo-core/platform/internal/testutil"
)

func setupBenchmarkRouter(b *testing.B) (*gin.Engine, *db.Pool, *registry.Registry) {
	gin.SetMode(gin.TestMode)
	
	pool := testutil.SetupTestDB(b)
	reg := &registry.Registry{}
	
	// Register test model
	reg.Register(&registry.Model{
		Name: "res.partner",
		Fields: []*registry.Field{
			{Name: "id", Type: "integer"},
			{Name: "name", Type: "char", Required: true},
			{Name: "email", Type: "char"},
		},
	})
	
	// Setup router
	recomputeMgr := computed.NewRecomputeManager(pool, reg)
	constraintValidator := constraint.NewValidator(pool, reg)
	securityService := security.NewService(pool, reg)
	
	router := SetupRouter(pool, reg, recomputeMgr, constraintValidator, securityService)
	
	return router, pool, reg
}

func BenchmarkRESTList(b *testing.B) {
	router, pool, reg := setupBenchmarkRouter(b)
	defer testutil.CleanupTestDB(b, pool)
	
	// Pre-create records
	recomputeMgr := computed.NewRecomputeManager(pool, reg)
	constraintValidator := constraint.NewValidator(pool, reg)
	
	model := reg.Get("res.partner")
	for i := 0; i < 100; i++ {
		_, err := operations.Create(context.Background(), pool, reg, recomputeMgr, constraintValidator, model, map[string]interface{}{
			"name":  "Benchmark Partner",
			"email": "bench@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	
	// Generate token
	token, err := auth.GenerateToken(1, "admin", "admin@example.com")
	if err != nil {
		b.Fatal(err)
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/api/v1/res.partner", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		
		if w.Code != http.StatusOK {
			b.Fatalf("Expected status 200, got %d", w.Code)
		}
	}
}

func BenchmarkRESTCreate(b *testing.B) {
	router, pool, _ := setupBenchmarkRouter(b)
	defer testutil.CleanupTestDB(b, pool)
	
	// Generate token
	token, err := auth.GenerateToken(1, "admin", "admin@example.com")
	if err != nil {
		b.Fatal(err)
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		body := map[string]interface{}{
			"name":  "New Partner",
			"email": "new@example.com",
		}
		jsonBody, _ := json.Marshal(body)
		
		req := httptest.NewRequest("POST", "/api/v1/res.partner", bytes.NewBuffer(jsonBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		
		if w.Code != http.StatusCreated {
			b.Fatalf("Expected status 201, got %d", w.Code)
		}
	}
}

func BenchmarkRESTRead(b *testing.B) {
	router, pool, reg := setupBenchmarkRouter(b)
	defer testutil.CleanupTestDB(b, pool)
	
	// Pre-create a record
	recomputeMgr := computed.NewRecomputeManager(pool, reg)
	constraintValidator := constraint.NewValidator(pool, reg)
	
	model := reg.Get("res.partner")
	id, err := operations.Create(context.Background(), pool, reg, recomputeMgr, constraintValidator, model, map[string]interface{}{
		"name":  "Read Partner",
		"email": "read@example.com",
	})
	if err != nil {
		b.Fatal(err)
	}
	
	// Generate token
	token, err := auth.GenerateToken(1, "admin", "admin@example.com")
	if err != nil {
		b.Fatal(err)
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/api/v1/res.partner/"+strconv.FormatInt(id, 10), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		
		if w.Code != http.StatusOK {
			b.Fatalf("Expected status 200, got %d", w.Code)
		}
	}
}

func BenchmarkRESTSearchRead(b *testing.B) {
	router, pool, reg := setupBenchmarkRouter(b)
	defer testutil.CleanupTestDB(b, pool)
	
	// Pre-create records
	recomputeMgr := computed.NewRecomputeManager(pool, reg)
	constraintValidator := constraint.NewValidator(pool, reg)
	
	model := reg.Get("res.partner")
	for i := 0; i < 100; i++ {
		_, err := operations.Create(context.Background(), pool, reg, recomputeMgr, constraintValidator, model, map[string]interface{}{
			"name":  "Search Partner",
			"email": "search@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	
	// Generate token
	token, err := auth.GenerateToken(1, "admin", "admin@example.com")
	if err != nil {
		b.Fatal(err)
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/api/v1/res.partner/search_read?domain=[[]]", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		
		if w.Code != http.StatusOK {
			b.Fatalf("Expected status 200, got %d", w.Code)
		}
	}
}

