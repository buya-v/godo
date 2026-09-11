package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/config"
	"github.com/gin-gonic/gin"
)

var cfgOnce sync.Once

// ensureTestConfig loads config once with a test secret to avoid panics in auth tests.
func ensureTestConfig(t *testing.T) {
	t.Helper()
	cfgOnce.Do(func() {
		os.Setenv("SECRET_KEY", "test-secret-key")
		if _, err := config.Load(); err != nil {
			t.Fatalf("failed to load config for tests: %v", err)
		}
	})
}

func setupTestAuthRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	// Add auth middleware
	router.Use(OptionalAuthMiddleware())

	// Test endpoint that requires auth
	router.GET("/protected", func(c *gin.Context) {
		uid, _ := c.Get("uid")
		c.JSON(http.StatusOK, gin.H{
			"user_id": uid,
			"message": "Protected resource",
		})
	})

	return router
}

func TestOptionalAuthMiddlewareWithToken(t *testing.T) {
	ensureTestConfig(t)
	router := setupTestAuthRouter()

	// Generate a valid token
	userID := int64(42)
	login := "testuser"
	email := "test@example.com"

	token, err := auth.GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Make request with token
	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// User ID should be from token
	uid := response["user_id"].(float64)
	if int64(uid) != userID {
		t.Errorf("Expected user_id %d, got %f", userID, uid)
	}
}

func TestOptionalAuthMiddlewareInvalidToken(t *testing.T) {
	router := setupTestAuthRouter()

	// Make request with invalid token
	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Bearer invalid.token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Should still process request (optional auth), but with uid=0
	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// User ID should be 0 for invalid token
	uid := response["user_id"].(float64)
	if int64(uid) != 0 {
		t.Errorf("Expected user_id 0 for invalid token, got %f", uid)
	}
}

func TestOptionalAuthMiddlewareNoToken(t *testing.T) {
	router := setupTestAuthRouter()

	// Make request without token
	req := httptest.NewRequest("GET", "/protected", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// User ID should be 0 when no token
	uid := response["user_id"].(float64)
	if int64(uid) != 0 {
		t.Errorf("Expected user_id 0 when no token, got %f", uid)
	}
}

func TestOptionalAuthMiddlewareInvalidFormat(t *testing.T) {
	router := setupTestAuthRouter()

	// Make request with invalid auth header format
	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "InvalidFormat token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	// User ID should be 0 for invalid format
	uid := response["user_id"].(float64)
	if int64(uid) != 0 {
		t.Errorf("Expected user_id 0 for invalid format, got %f", uid)
	}
}

func TestOptionalAuthMiddlewareSkipLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(OptionalAuthMiddleware())

	// Login endpoint
	router.POST("/auth/login", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "login endpoint"})
	})

	// Make request to login endpoint
	req := httptest.NewRequest("POST", "/auth/login", bytes.NewBufferString(`{}`))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestAuthMiddlewareWithValidToken(t *testing.T) {
	ensureTestConfig(t)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/protected", func(c *gin.Context) {
		uid, _ := c.Get("uid")
		c.JSON(http.StatusOK, gin.H{"user_id": uid})
	})

	// Generate token
	token, err := auth.GenerateToken(1, "test", "test@example.com")
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Make request with token
	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestAuthMiddlewareInvalidToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "should not reach here"})
	})

	// Make request with invalid token
	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Bearer invalid.token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d", w.Code)
	}
}

func TestAuthMiddlewareNoToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "should not reach here"})
	})

	// Make request without token - should require authentication
	req := httptest.NewRequest("GET", "/protected", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	// Authentication is now required - should return 401 Unauthorized
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d", w.Code)
	}
}

func TestAuthMiddlewareInvalidHeaderFormat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "should not reach here"})
	})

	req := httptest.NewRequest("GET", "/protected", nil)
	req.Header.Set("Authorization", "Token something")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 for invalid auth header format, got %d", w.Code)
	}
}

func TestAuthMiddlewareHealthCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Make request to health endpoint (should skip auth)
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestAuthMiddlewareAPIInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/api/v1", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"version": "1.0"})
	})
	router.GET("/api/v1/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"version": "1.0"})
	})

	// Test /api/v1 (should skip auth)
	req := httptest.NewRequest("GET", "/api/v1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200 for /api/v1, got %d", w.Code)
	}

	// Test /api/v1/ (should skip auth)
	req2 := httptest.NewRequest("GET", "/api/v1/", nil)
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)

	if w2.Code != http.StatusOK {
		t.Errorf("Expected status 200 for /api/v1/, got %d", w2.Code)
	}
}

func TestAuthMiddlewareStoresAllClaims(t *testing.T) {
	ensureTestConfig(t)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(AuthMiddleware())

	router.GET("/check-claims", func(c *gin.Context) {
		uid, _ := c.Get("uid")
		login, _ := c.Get("login")
		email, _ := c.Get("email")
		token, _ := c.Get("token")

		c.JSON(http.StatusOK, gin.H{
			"uid":   uid,
			"login": login,
			"email": email,
			"token": token,
		})
	})

	// Generate token
	token, err := auth.GenerateToken(42, "testlogin", "test@example.com")
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	req := httptest.NewRequest("GET", "/check-claims", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["login"] != "testlogin" {
		t.Errorf("Expected login 'testlogin', got %v", response["login"])
	}
	if response["email"] != "test@example.com" {
		t.Errorf("Expected email 'test@example.com', got %v", response["email"])
	}
	if response["token"] != token {
		t.Error("Expected token to be stored in context")
	}
}

func TestOptionalAuthMiddlewareStoresAllClaims(t *testing.T) {
	ensureTestConfig(t)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(OptionalAuthMiddleware())

	router.GET("/check-claims", func(c *gin.Context) {
		uid, _ := c.Get("uid")
		login, _ := c.Get("login")
		email, _ := c.Get("email")
		token, _ := c.Get("token")

		c.JSON(http.StatusOK, gin.H{
			"uid":   uid,
			"login": login,
			"email": email,
			"token": token,
		})
	})

	// Generate token
	token, err := auth.GenerateToken(99, "optionaluser", "optional@example.com")
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	req := httptest.NewRequest("GET", "/check-claims", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if response["login"] != "optionaluser" {
		t.Errorf("Expected login 'optionaluser', got %v", response["login"])
	}
	if response["email"] != "optional@example.com" {
		t.Errorf("Expected email 'optional@example.com', got %v", response["email"])
	}
}
