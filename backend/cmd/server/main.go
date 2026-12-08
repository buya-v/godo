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
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/actions"
	"github.com/buya-v/godo/internal/api/jsonrpc"
	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/api/rest"
	"github.com/buya-v/godo/internal/attachment"
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/cron"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/logger"
	"github.com/buya-v/godo/internal/models"
	"github.com/buya-v/godo/internal/modules" // Import the modules package
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/report"
	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/sequence"

	// Import modules to trigger their init() functions
	// This registers models in the registry, but they won't be used until the module is installed
	_ "github.com/buya-v/godo/modules/accounting"
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/cooperative"
	_ "github.com/buya-v/godo/modules/crm"
	_ "github.com/buya-v/godo/modules/inventory"
	_ "github.com/buya-v/godo/modules/mail"
	_ "github.com/buya-v/godo/modules/product"
	_ "github.com/buya-v/godo/modules/project"
	_ "github.com/buya-v/godo/modules/sales"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		// Can't use logger yet, use fmt to stderr
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	if err := logger.Init(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	log.Info().Msg("Starting godo")

	// Validate configuration. Outside development mode an unset or default
	// signing secret is fatal: the server must not run with a guessable key.
	if err := cfg.Validate(); err != nil {
		log.Error().Err(err).Msg("Refusing to start: invalid security configuration")
		fmt.Fprintf(os.Stderr, "godo: refusing to start: %v\n", err)
		os.Exit(1)
	}

	// Initialize database
	ctx := context.Background()
	dbPool, err := db.NewPool(ctx, &db.Config{
		Host:               cfg.Database.Host,
		Port:               cfg.Database.Port,
		User:               cfg.Database.User,
		Password:           cfg.Database.Password,
		Name:               cfg.Database.Name,
		SSLMode:            cfg.Database.SSLMode,
		MaxConnections:     cfg.Database.MaxConnections,
		MaxIdleConns:       cfg.Database.MaxIdleConns,
		ConnMaxLifetime:    cfg.Database.ConnMaxLifetime,
		LogQueries:         cfg.Database.LogQueries,
		SlowQueryThreshold: cfg.Database.SlowQueryThreshold,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize database")
	}
	defer dbPool.Close()

	// Realtime bus wake-ups (BUS-001a). Redis carries only the wake-up; the
	// notifications themselves live in bus_bus, so an unavailable Redis costs a
	// poll interval, not a notification. A client that cannot be created or
	// pinged leaves the bus without a waker rather than failing startup.
	busRedis := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if pingErr := busRedis.Ping(ctx).Err(); pingErr != nil {
		log.Warn().Err(pingErr).Str("addr", fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)).
			Msg("Redis unavailable; bus streams will fall back to polling bus_bus")
	} else {
		bus.InitRedis(busRedis)
		log.Info().Str("addr", fmt.Sprintf("%s:%d", cfg.Redis.Host, cfg.Redis.Port)).Msg("Realtime bus wake-ups enabled")
	}
	defer busRedis.Close()

	// Migrations must complete before module discovery/bootstrap and before
	// readiness is exposed. Failing fast prevents a live server with an empty
	// or partially initialized application schema.
	migrationsPath := "./migrations"
	if _, statErr := os.Stat(migrationsPath); os.IsNotExist(statErr) {
		migrationsPath = "./backend/migrations"
	}
	if err := db.RunMigrations(ctx, dbPool, migrationsPath); err != nil {
		log.Fatal().Err(err).Str("path", migrationsPath).Msg("Failed to run database migrations")
	}
	log.Info().Str("path", migrationsPath).Msg("Database migrations applied")

	// Initialize model registry
	// Models are now loaded automatically via module init() functions
	reg := registry.GetRegistry()

	// Discover modules
	// Try multiple paths (Docker vs local development)
	modulePath := "./modules" // Docker container path (default)
	if _, err := os.Stat(modulePath); os.IsNotExist(err) {
		modulePath = "./backend/modules" // Local development path
		if _, err := os.Stat(modulePath); os.IsNotExist(err) {
			modulePath = "/app/modules" // Alternative Docker path
		}
	}
	discoverer := modules.NewDiscoverer(modulePath)
	if err := discoverer.Discover(); err != nil {
		log.Fatal().Err(err).Msgf("Failed to discover modules: %v", err)
	}
	log.Info().Int("modules", len(discoverer.ListModules())).Msg("Modules discovered")

	// Initialize module loader and installer
	moduleLoader := modules.NewLoader(discoverer, reg, dbPool)
	moduleInstaller := modules.NewInstaller(discoverer, moduleLoader, dbPool, reg)

	// Register computed field compute methods
	if err := models.RegisterComputedFields(dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to register computed fields")
	} else {
		log.Info().Msg("Computed fields registered successfully")
	}

	// Register model methods
	if err := models.RegisterMethods(dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to register model methods")
	} else {
		log.Info().Msg("Model methods registered successfully")
	}

	// Initialize parameter service (database-backed system parameters)
	config.InitParameterService(dbPool)
	log.Info().Msg("Parameter service initialized")

	// Initialize sequence service (number sequences)
	sequence.InitSequenceService(dbPool)
	log.Info().Msg("Sequence service initialized")

	// Initialize attachment service (file uploads)
	filestorePath := "./data/filestore" // Default filestore path
	if fsp := os.Getenv("FILESTORE_PATH"); fsp != "" {
		filestorePath = fsp
	}
	attachment.InitAttachmentService(dbPool, filestorePath, true)
	log.Info().Str("path", filestorePath).Msg("Attachment service initialized")

	// Initialize cron scheduler
	cronScheduler := cron.InitScheduler(dbPool)
	// Bind the scheduled bus-notification GC (migration 000062, BUS-001c) to
	// bus.GC; the scheduler has no handler for a code it does not know.
	bus.RegisterCron(cronScheduler, dbPool)
	cronScheduler.Start()
	defer cronScheduler.Stop()
	log.Info().Msg("Cron scheduler started")

	// Initialize server action executor
	actions.InitServerActionExecutor(dbPool, reg)
	log.Info().Msg("Server action executor initialized")

	// Initialize report engine
	report.InitReportEngine(dbPool, reg)
	log.Info().Msg("Report engine initialized")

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

	// Bootstrap the admin user on a first run. Outside development mode its
	// password is GODO_ADMIN_PASSWORD or a generated one (logged once); an
	// existing admin still on the development password "admin" is rotated to
	// GODO_ADMIN_PASSWORD or the start is refused. A failure stops the start.
	if err := models.BootstrapDefaultUser(ctx, dbPool, cfg.Security.Development); err != nil {
		if !cfg.Security.Development {
			log.Fatal().Err(err).Msg("Failed to bootstrap admin user")
		}
		log.Warn().Err(err).Msg("Failed to bootstrap default user")
	}

	// Bootstrap default access rights
	if err := models.BootstrapDefaultAccessRights(ctx, dbPool, reg); err != nil {
		log.Warn().Err(err).Msg("Failed to bootstrap default access rights")
	}

	// Auto-install modules marked with auto_install: true
	for _, module := range discoverer.ListModules() {
		if module.Manifest != nil && module.Manifest.AutoInstall {
			log.Info().Str("module", module.Name).Msg("Auto-installing module")
			if err := moduleInstaller.Install(ctx, module.Name); err != nil {
				log.Warn().Err(err).Str("module", module.Name).Msg("Failed to auto-install module")
			} else {
				log.Info().Str("module", module.Name).Msg("Module installed successfully")
			}
		}
	}

	// Initialize security service first (needed for test security setup)
	securityService := security.NewService(dbPool)
	if err := securityService.LoadAccessRights(ctx); err != nil {
		log.Warn().Err(err).Msg("Failed to load access rights")
	}
	if err := securityService.LoadFieldAccessRights(ctx); err != nil {
		log.Warn().Err(err).Msg("Failed to load field access rights")
	}
	if err := securityService.LoadRecordRules(ctx); err != nil {
		log.Warn().Err(err).Msg("Failed to load record rules")
	}
	log.Info().Msg("Security service initialized")

	// Setup test security (test/test user with limited permissions) and dump
	// the security state, in development mode only: outside it the well-known
	// test credential is never created, reset or reactivated.
	// Outside development mode this deactivates a test/test user left by an
	// earlier development boot; failing to check it stops the start.
	if ran, err := models.SetupDevelopmentSecurity(ctx, dbPool, cfg.Security.Development); err != nil {
		if !cfg.Security.Development {
			log.Fatal().Err(err).Msg("Failed to retire the development test user")
		}
		log.Warn().Err(err).Msg("Failed to setup test security")
	} else if ran {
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
	router := setupRouter(cfg, dbPool, reg, securityService, discoverer, moduleLoader, moduleInstaller)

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

// respondWithError sends a JSON error response and sets the HTTP status code.
func respondWithError(c *gin.Context, httpStatus int, err error) {
	c.JSON(httpStatus, gin.H{"error": err.Error()})
}

func setupRouter(cfg *config.Config, dbPool *db.Pool, reg *registry.Registry, securityService *security.Service,
	discoverer *modules.Discoverer, moduleLoader *modules.Loader, moduleInstaller *modules.Installer) *gin.Engine {
	if cfg.Logging.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.RedirectTrailingSlash = false // Disable automatic trailing slash redirect

	// gzip must not wrap the SSE bus stream: compression buffers, which would
	// hold notifications until the stream finally ends.
	compressionCfg := middleware.DefaultCompressionConfig()
	compressionCfg.ExcludedPaths = append(compressionCfg.ExcludedPaths, bus.StreamPath)
	router.Use(middleware.CompressionWithConfig(compressionCfg))

	// Add request ID middleware for log correlation (should be early in the chain)
	router.Use(middleware.RequestIDMiddleware())

	// Add request/response body logging if enabled (debug mode)
	if cfg.Logging.LogRequestBody || cfg.Logging.LogResponseBody {
		logConfig := middleware.DefaultRequestLoggingConfig()
		logConfig.LogRequestBody = cfg.Logging.LogRequestBody
		logConfig.LogResponseBody = cfg.Logging.LogResponseBody
		router.Use(middleware.RequestLoggingMiddleware(logConfig))
	}

	// CORS middleware - use configuration
	corsOrigins := cfg.Security.AllowedOrigins
	if len(corsOrigins) == 0 || (len(corsOrigins) == 1 && corsOrigins[0] == "*") {
		// Default to common development origins if not configured
		corsOrigins = []string{"http://localhost:5173", "http://localhost:3000", "http://localhost:3001", "http://localhost:4000", "http://localhost:8080"}
	}

	router.Use(cors.New(cors.Config{
		AllowOrigins:     corsOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Content-Length", "Accept-Encoding", "X-CSRF-Token", "Authorization", "accept", "origin", "Cache-Control", "X-Requested-With", "X-Request-ID", "If-None-Match", "If-Modified-Since"},
		ExposeHeaders:    []string{"Content-Length", "X-Request-ID", "X-Response-Time", "ETag", "Cache-Control", "Last-Modified", "Vary"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Add ETag middleware for HTTP caching (after CORS, before rate limiting).
	// ETag buffers the whole response to hash it, so the SSE bus stream is
	// skipped: buffering would stall the stream until it ended.
	etagCfg := middleware.DefaultETagConfig()
	etagCfg.SkipPaths = append(etagCfg.SkipPaths, bus.StreamPath)
	router.Use(middleware.ETagMiddlewareWithConfig(etagCfg))

	// Add rate limiting middleware (before auth to limit brute force)
	router.Use(middleware.APIRateLimitMiddleware())

	// Add authentication middleware (optional for now - development mode)
	router.Use(middleware.OptionalAuthMiddleware())

	// Add security middleware (adds security context to requests)
	router.Use(middleware.SecurityMiddleware(securityService, dbPool))

	// Health check endpoints
	healthHandler := rest.NewHealthHandler(dbPool)
	router.GET("/health", healthHandler.HealthSimple)    // Simple health (for load balancers)
	router.GET("/health/detailed", healthHandler.Health) // Detailed health with metrics
	router.GET("/ready", healthHandler.Ready)            // Readiness probe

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
				respondWithError(c, http.StatusBadRequest, fmt.Errorf("Invalid request: %w", err))
				return
			}

			ctx := c.Request.Context()
			resp, err := auth.Authenticate(ctx, dbPool, req.Login, req.Password)
			if err != nil {
				// Log failed login attempt
				auditLogger.LogLogin(ctx, 0, false, c.ClientIP(), c.Request.UserAgent())
				respondWithError(c, http.StatusUnauthorized, err)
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

	// The /api/v1 info endpoint is registered by rest.Router.SetupRoutes so
	// the route main.go serves is the one exercised by the REST tests.

	// JSON-RPC endpoint (register before REST to avoid conflicts)
	jsonrpcServer := jsonrpc.NewServer()
	// Odoo model calls always require an authenticated request identity. Keep
	// the development-wide optional auth policy for read-only REST endpoints,
	// but do not allow anonymous writes (or model introspection) over JSON-RPC.
	router.POST("/jsonrpc", middleware.AuthMiddleware(), jsonrpcServer.HandleRequest)
	router.POST("/jsonrpc/batch", middleware.AuthMiddleware(), jsonrpcServer.HandleBatch)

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
	// The _sql_constraints messages the JSON-RPC envelope uses to translate a
	// database-level unique or check violation into the reference's text.
	models.RegisterSQLConstraintMessages(reg)
	// JSON-RPC calls enforce the same registered constraints as REST.
	jsonrpc.RegisterModelService(jsonrpcServer, dbPool, reg, restRouter.GetConstraintValidator())

	restRouter.SetupRoutes()

	// Setup module management routes
	moduleRouter := rest.NewModuleRouter(discoverer, moduleInstaller, dbPool, securityService)
	api := router.Group("/api/v1")
	moduleRouter.SetupModuleRoutes(api)

	// Setup static file serving for module assets
	staticHandler := modules.NewStaticHandler(discoverer)
	router.GET("/static/:module/*filepath", staticHandler.ServeStatic())

	// API endpoint to get asset manifest for frontend
	api.GET("/assets/manifest", func(c *gin.Context) {
		manifest := staticHandler.GetAssetManifest()
		c.JSON(200, manifest)
	})

	// API endpoint to get asset statistics
	api.GET("/assets/stats", func(c *gin.Context) {
		stats := staticHandler.GetAssetStats()
		c.JSON(200, stats)
	})

	// API endpoint to clear asset cache (useful after module updates)
	api.POST("/assets/clear-cache", func(c *gin.Context) {
		staticHandler.ClearCache()
		c.JSON(200, gin.H{"success": true, "message": "Asset cache cleared"})
	})

	return router
}
