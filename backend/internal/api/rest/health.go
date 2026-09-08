package rest

import (
	"context"
	"net/http"
	"runtime"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HealthHandler handles health check requests
type HealthHandler struct {
	dbPool    *db.Pool
	startTime time.Time
}

// NewHealthHandler creates a new health handler
func NewHealthHandler(dbPool *db.Pool) *HealthHandler {
	return &HealthHandler{
		dbPool:    dbPool,
		startTime: time.Now(),
	}
}

// HealthResponse represents the health check response
type HealthResponse struct {
	Status    string           `json:"status"`
	Timestamp int64            `json:"timestamp"`
	Uptime    string           `json:"uptime"`
	Version   string           `json:"version"`
	Checks    map[string]Check `json:"checks"`
	System    SystemInfo       `json:"system"`
	DBPool    *DBPoolInfo      `json:"db_pool,omitempty"`
}

// Check represents a single health check result
type Check struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Latency string `json:"latency,omitempty"`
}

// SystemInfo contains system metrics
type SystemInfo struct {
	GoVersion    string `json:"go_version"`
	NumCPU       int    `json:"num_cpu"`
	NumGoroutine int    `json:"num_goroutine"`
	MemAlloc     string `json:"memory_alloc"`
	MemTotal     string `json:"memory_total"`
	MemSys       string `json:"memory_sys"`
	GCPauseTotal string `json:"gc_pause_total,omitempty"`
	NumGC        uint32 `json:"num_gc,omitempty"`
}

// DBPoolInfo contains database pool statistics
type DBPoolInfo struct {
	MaxConns          int32 `json:"max_conns"`
	TotalConns        int32 `json:"total_conns"`
	IdleConns         int32 `json:"idle_conns"`
	AcquiredConns     int32 `json:"acquired_conns"`
	ConstructingConns int32 `json:"constructing_conns"`
	AcquireCount      int64 `json:"acquire_count"`
	EmptyAcquireCount int64 `json:"empty_acquire_count"`
	CanceledAcquires  int64 `json:"canceled_acquires"`
}

// Health returns detailed health status
func (h *HealthHandler) Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	checks := make(map[string]Check)
	overallStatus := "ok"

	// Database health check
	dbCheck := h.checkDatabase(ctx)
	checks["database"] = dbCheck
	if dbCheck.Status != "ok" {
		overallStatus = "degraded"
	}

	// Memory stats
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	// Get DB pool stats
	var dbPoolInfo *DBPoolInfo
	if stats := h.dbPool.Stats(); stats != nil {
		dbPoolInfo = &DBPoolInfo{
			MaxConns:          stats.MaxConns(),
			TotalConns:        stats.TotalConns(),
			IdleConns:         stats.IdleConns(),
			AcquiredConns:     stats.AcquiredConns(),
			ConstructingConns: stats.ConstructingConns(),
			AcquireCount:      stats.AcquireCount(),
			EmptyAcquireCount: stats.EmptyAcquireCount(),
			CanceledAcquires:  stats.CanceledAcquireCount(),
		}
	}

	// Build response
	response := HealthResponse{
		Status:    overallStatus,
		Timestamp: time.Now().Unix(),
		Uptime:    time.Since(h.startTime).Round(time.Second).String(),
		Version:   "1.0.0",
		Checks:    checks,
		System: SystemInfo{
			GoVersion:    runtime.Version(),
			NumCPU:       runtime.NumCPU(),
			NumGoroutine: runtime.NumGoroutine(),
			MemAlloc:     formatBytes(memStats.Alloc),
			MemTotal:     formatBytes(memStats.TotalAlloc),
			MemSys:       formatBytes(memStats.Sys),
			GCPauseTotal: time.Duration(memStats.PauseTotalNs).String(),
			NumGC:        memStats.NumGC,
		},
		DBPool: dbPoolInfo,
	}

	statusCode := http.StatusOK
	if overallStatus != "ok" {
		statusCode = http.StatusServiceUnavailable
	}

	c.JSON(statusCode, response)
}

// HealthSimple returns a simple health status (for load balancers)
func (h *HealthHandler) HealthSimple(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	// Quick database ping
	if err := h.dbPool.HealthCheck(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "unhealthy",
			"error":  "database unreachable",
		})
		return
	}
	var schemaReady bool
	if err := h.dbPool.QueryRow(ctx, `SELECT to_regclass('public.ir_model') IS NOT NULL AND to_regclass('public.res_users') IS NOT NULL`).Scan(&schemaReady); err != nil || !schemaReady {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "reason": "application schema not initialized"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "ok",
		"timestamp": time.Now().Unix(),
	})
}

// Ready returns readiness status
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	// Check if database is ready
	if err := h.dbPool.HealthCheck(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status": "not_ready",
			"reason": "database not available",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "ready",
	})
}

// checkDatabase performs a database health check
func (h *HealthHandler) checkDatabase(ctx context.Context) Check {
	start := time.Now()

	if err := h.dbPool.HealthCheck(ctx); err != nil {
		return Check{
			Status:  "error",
			Message: err.Error(),
			Latency: time.Since(start).String(),
		}
	}

	// Get connection pool stats
	stats := h.dbPool.Stats()

	return Check{
		Status:  "ok",
		Message: formatPoolStats(stats),
		Latency: time.Since(start).String(),
	}
}

// formatBytes formats bytes to human readable string
func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return formatUint(bytes) + " B"
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return formatFloat(float64(bytes)/float64(div)) + " " + string("KMGTPE"[exp]) + "iB"
}

func formatUint(n uint64) string {
	return formatInt(int64(n))
}

func formatInt(n int64) string {
	if n < 0 {
		return "-" + formatInt(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return formatInt(n/10) + string(rune('0'+n%10))
}

func formatFloat(f float64) string {
	// Simple formatting to 1 decimal place
	whole := int64(f)
	frac := int64((f - float64(whole)) * 10)
	if frac < 0 {
		frac = -frac
	}
	return formatInt(whole) + "." + formatInt(frac)
}

// formatPoolStats formats database pool statistics
func formatPoolStats(stats *pgxpool.Stat) string {
	if stats == nil {
		return "pool stats unavailable"
	}
	return "conns: " + formatInt(int64(stats.TotalConns())) +
		", idle: " + formatInt(int64(stats.IdleConns())) +
		", acquired: " + formatInt(int64(stats.AcquiredConns()))
}
