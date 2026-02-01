// +build benchmark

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
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/testutil"
)

func setupBenchmarkRouter(b *testing.B) (*gin.Engine, *db.Pool, *registry.Registry) {
	gin.SetMode(gin.TestMode)
	
	// Create a test database pool manually for benchmarks
	ctx := context.Background()
	pool, err := db.NewPool(ctx, &db.Config{
		Host:     "localhost",
		Port:     5433,
		User:     "godo",
		Password: "godo",
		Name:     "godo_test",
		SSLMode:  "disable",
	})
	if err != nil {
		b.Fatalf("Failed to create test database pool: %v", err)
	}
	
	reg := registry.GetRegistry()
	
	// Register test model using NewModel
	partnerFields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
	}
	
	err = reg.Register(registry.NewModel("res.partner", "res_partner", "Partners", "", partnerFields))
	if err != nil {
		b.Fatalf("Failed to register model: %v", err)
	}
	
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

