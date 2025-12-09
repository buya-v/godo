package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"

	"github.com/odoo-core/platform/internal/api/jsonrpc"
	"github.com/odoo-core/platform/internal/api/middleware"
	"github.com/odoo-core/platform/internal/api/rest"
	"github.com/odoo-core/platform/internal/auth"
	"github.com/odoo-core/platform/internal/security"
	"github.com/odoo-core/platform/internal/config"
	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/logger"
	"github.com/odoo-core/platform/internal/models"
	"github.com/odoo-core/platform/internal/orm/registry"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		panic(fmt.Sprintf("Failed to load configuration: %v", err))
	}

	// Initialize logger
	logger.Init(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output)
	log.Info().Msg("Starting godo")

	// Initialize database
	ctx := context.Background()
	dbPool, err := db.NewPool(ctx, &db.Config{
		Host:            cfg.Database.Host,
		Port:            cfg.Database.Port,
		User:            cfg.Database.User,
		Password:        cfg.Database.Password,
		Name:            cfg.Database.Name,
		SSLMode:         cfg.Database.SSLMode,
		MaxConnections:  cfg.Database.MaxConnections,
		MaxIdleConns:    cfg.Database.MaxIdleConns,
		ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize database")
	}
	defer dbPool.Close()

	// Initialize model registry
	reg := registry.GetRegistry()
	
	// Load core models
	if err := models.LoadCoreModels(reg); err != nil {
		log.Fatal().Err(err).Msg("Failed to load core models")
	}
	
	// Register computed field compute methods
	if err := models.RegisterComputedFields(dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to register computed fields")
	} else {
		log.Info().Msg("Computed fields registered successfully")
	}
	
	log.Info().Int("models", reg.Count()).Msg("Core models loaded")
	// Log all registered models for debugging
	modelNames := reg.List()
	log.Info().Strs("models", modelNames).Msg("Registered models")
	
	// Bootstrap models in database (ir_model table)
	if err := models.BootstrapModels(ctx, dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to bootstrap models")
	} else {
		log.Info().Msg("Models bootstrapped in database")
	}
	
	// Bootstrap default admin user
	if err := models.BootstrapDefaultUser(ctx, dbPool); err != nil {
		log.Warn().Err(err).Msg("Failed to bootstrap default user")
	}

	// Bootstrap default access rights
	if err := models.BootstrapDefaultAccessRights(ctx, dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to bootstrap default access rights")
	}

	// Initialize security service first (needed for test security setup)
	securityService := security.NewService(dbPool)
	if err := securityService.LoadAccessRights(ctx); err != nil {
		log.Warn().Err(err).Msg("Failed to load access rights")
	}
	if err := securityService.LoadRecordRules(ctx); err != nil {
		log.Warn().Err(err).Msg("Failed to load record rules")
	}
	log.Info().Msg("Security service initialized")

	// Setup test security (test user with limited permissions)
	if err := models.SetupTestSecurity(ctx, dbPool); err != nil {
		log.Warn().Err(err).Msg("Failed to setup test security")
	} else {
		log.Info().Msg("Test security setup complete (test/test user with limited permissions)")
		// Reload access rights after creating test user permissions
		if err := securityService.Reload(ctx); err != nil {
			log.Warn().Err(err).Msg("Failed to reload access rights after test setup")
		}
		// Debug security state
		if err := models.DebugSecurityState(ctx, dbPool); err != nil {
			log.Warn().Err(err).Msg("Failed to debug security state")
		}
	}

	// Setup router
	router := setupRouter(cfg, dbPool, reg, securityService)

	// Create HTTP server
	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	// Start server in goroutine
	go func() {
		log.Info().
			Str("host", cfg.Server.Host).
			Int("port", cfg.Server.Port).
			Msg("Server starting")
		
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Failed to start server")
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("Server forced to shutdown")
	}

	log.Info().Msg("Server exited")
}

func setupRouter(cfg *config.Config, dbPool *db.Pool, reg *registry.Registry, securityService *security.Service) *gin.Engine {
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.RedirectTrailingSlash = false  // Disable automatic trailing slash redirect
	
	// CORS middleware - use configuration
	corsOrigins := cfg.Security.AllowedOrigins
	if len(corsOrigins) == 0 || (len(corsOrigins) == 1 && corsOrigins[0] == "*") {
		// Default to common development origins if not configured
		corsOrigins = []string{"http://localhost:5173", "http://localhost:3000", "http://localhost:8080"}
	}
	
	router.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Content-Length", "Accept-Encoding", "X-CSRF-Token", "Authorization", "accept", "origin", "Cache-Control", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
	
	// Add rate limiting middleware (before auth to limit brute force)
	router.Use(middleware.APIRateLimitMiddleware())
	
	// Add authentication middleware (optional for now - development mode)
	router.Use(middleware.OptionalAuthMiddleware())
	
	// Add security middleware (adds security context to requests)
	router.Use(middleware.SecurityMiddleware(securityService))

	// Health check endpoint
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"timestamp": time.Now().Unix(),
		})
	})

	// Initialize audit logger
	auditLogger := security.NewAuditLogger(dbPool, true) // Enable audit logging
	
	// Authentication endpoints (register before REST routes to avoid conflicts)
	// Use stricter rate limiting for auth endpoints
	authGroup := router.Group("/auth")
	authGroup.Use(middleware.AuthRateLimitMiddleware())
	{
		authGroup.POST("/login", func(c *gin.Context) {
			var req struct {
				Login    string `json:"login" binding:"required"`
				Password string `json:"password" binding:"required"`
			}
			
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
				return
			}
			
			ctx := c.Request.Context()
			resp, err := auth.Authenticate(ctx, dbPool, req.Login, req.Password)
			if err != nil {
				// Log failed login attempt
				auditLogger.LogLogin(ctx, 0, false, c.ClientIP(), c.Request.UserAgent())
				c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
				return
			}
			
			// Log successful login
			auditLogger.LogLogin(ctx, resp.UserID, true, c.ClientIP(), c.Request.UserAgent())
			c.JSON(http.StatusOK, resp)
		})
		
		authGroup.POST("/logout", func(c *gin.Context) {
			// Log logout
			ctx := c.Request.Context()
			if uid, exists := c.Get("uid"); exists {
				if userID, ok := uid.(int64); ok {
					auditLogger.LogLogout(ctx, userID, c.ClientIP(), c.Request.UserAgent())
				}
			}
			// For JWT, logout is client-side (token deletion)
			// In production, you might want to maintain a token blacklist
			c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})
		})
	}

	// API base endpoint handler
	apiInfoHandler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "godo API",
			"version": "1.0.0",
			"endpoints": gin.H{
				"health": "/health",
				"api_base": "/api/v1",
				"model_list": "GET /api/v1/:model",
				"model_read": "GET /api/v1/:model/:id",
				"model_create": "POST /api/v1/:model",
				"model_update": "PUT /api/v1/:model/:id",
				"model_delete": "DELETE /api/v1/:model/:id",
				"search_read": "POST /api/v1/:model/search_read",
				"call_method": "POST /api/v1/:model/call_kw/:method",
				"jsonrpc": "POST /jsonrpc",
			},
		})
	}

	// Register API base endpoints with exact path matching
	router.GET("/api/v1", apiInfoHandler)
	router.GET("/api/v1/", apiInfoHandler)

	// JSON-RPC endpoint (register before REST to avoid conflicts)
	jsonrpcServer := jsonrpc.NewServer()
	router.POST("/jsonrpc", jsonrpcServer.HandleRequest)
	router.POST("/jsonrpc/batch", jsonrpcServer.HandleBatch)

	// REST API routes (register last, after base endpoints)
	restRouter := rest.NewRouter(router, dbPool, reg)
	
	// Set audit logger in router (if router supports it)
	// For now, we'll pass it via context or add it to router struct
	
	// Register constraints
	if err := models.RegisterConstraints(dbPool, restRouter.GetConstraintValidator()); err != nil {
		log.Warn().Err(err).Msg("Failed to register constraints")
	} else {
		log.Info().Msg("Constraints registered successfully")
	}
	
	restRouter.SetupRoutes()

	return router
}

