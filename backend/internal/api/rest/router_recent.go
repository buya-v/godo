package rest

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// RecentRecord represents a recently viewed record
type RecentRecord struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	ModelID   string    `json:"model_id"`
	ResID     int64     `json:"res_id"`
	ResName   string    `json:"res_name"`
	ViewedAt  time.Time `json:"viewed_at"`
	ModelName string    `json:"model_name,omitempty"` // Populated from model description
}

// SetupRecentRoutes sets up recent records routes
func (r *Router) SetupRecentRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/recent", r.GetRecentRecords)
		api.POST("/recent", r.TrackRecentRecord)
		api.DELETE("/recent", r.ClearRecentRecords)
		api.DELETE("/recent/:id", r.DeleteRecentRecord)
	}
}

// GetRecentRecords returns user's recently viewed records
func (r *Router) GetRecentRecords(c *gin.Context) {
	ctx := c.Request.Context()

	// Get current user ID
	userID, ok := r.getCurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Authentication required",
		})
		return
	}

	// Optional model filter
	modelFilter := c.Query("model")

	// Limit (default 20, max 50)
	limit := 20
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	// Build query
	query := `
		SELECT id, user_id, model_id, res_id, COALESCE(res_name, ''), viewed_at
		FROM ir_recent
		WHERE user_id = $1
	`
	args := []interface{}{userID}

	if modelFilter != "" {
		query += ` AND model_id = $2`
		args = append(args, modelFilter)
	}

	query += ` ORDER BY viewed_at DESC LIMIT ` + strconv.Itoa(limit)

	rows, err := r.dbPool.Query(ctx, query, args...)
	if err != nil {
		log.Error().Err(err).Msg("Failed to query recent records")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch recent records",
		})
		return
	}
	defer rows.Close()

	var records []RecentRecord
	for rows.Next() {
		var rec RecentRecord
		if err := rows.Scan(&rec.ID, &rec.UserID, &rec.ModelID, &rec.ResID, &rec.ResName, &rec.ViewedAt); err != nil {
			log.Error().Err(err).Msg("Failed to scan recent record")
			continue
		}

		// Add model description if available
		if model, ok := r.registry.Get(rec.ModelID); ok {
			rec.ModelName = model.Description()
		}

		records = append(records, rec)
	}

	if records == nil {
		records = []RecentRecord{} // Return empty array instead of null
	}

	c.JSON(http.StatusOK, gin.H{
		"records": records,
		"count":   len(records),
	})
}

// TrackRecentRecord records a view of a record
func (r *Router) TrackRecentRecord(c *gin.Context) {
	ctx := c.Request.Context()

	// Get current user ID
	userID, ok := r.getCurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Authentication required",
		})
		return
	}

	// Parse request body
	var req struct {
		ModelID string `json:"model_id" binding:"required"`
		ResID   int64  `json:"res_id" binding:"required"`
		ResName string `json:"res_name"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request: model_id and res_id are required",
		})
		return
	}

	// Verify model exists
	if !r.registry.Exists(req.ModelID) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Unknown model: " + req.ModelID,
		})
		return
	}

	// Check user has read permission on the model
	if !r.hasPermissionSilent(ctx, req.ModelID, security.PermRead) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Access denied to model: " + req.ModelID,
		})
		return
	}

	// Upsert the recent record (update viewed_at if exists, insert if not)
	query := `
		INSERT INTO ir_recent (user_id, model_id, res_id, res_name, viewed_at)
		VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id, model_id, res_id)
		DO UPDATE SET
			res_name = EXCLUDED.res_name,
			viewed_at = CURRENT_TIMESTAMP,
			write_date = CURRENT_TIMESTAMP
		RETURNING id
	`

	var id int64
	err := r.dbPool.QueryRow(ctx, query, userID, req.ModelID, req.ResID, req.ResName).Scan(&id)
	if err != nil {
		log.Error().Err(err).Msg("Failed to track recent record")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to track record view",
		})
		return
	}

	// Clean up old records (keep only last 100 per user)
	cleanupQuery := `
		DELETE FROM ir_recent
		WHERE user_id = $1
		AND id NOT IN (
			SELECT id FROM ir_recent
			WHERE user_id = $1
			ORDER BY viewed_at DESC
			LIMIT 100
		)
	`
	_, _ = r.dbPool.Exec(ctx, cleanupQuery, userID)

	c.JSON(http.StatusOK, gin.H{
		"id":      id,
		"success": true,
	})
}

// ClearRecentRecords clears all recent records for current user
func (r *Router) ClearRecentRecords(c *gin.Context) {
	ctx := c.Request.Context()

	// Get current user ID
	userID, ok := r.getCurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Authentication required",
		})
		return
	}

	// Optional model filter
	modelFilter := c.Query("model")

	var query string
	var args []interface{}

	if modelFilter != "" {
		query = `DELETE FROM ir_recent WHERE user_id = $1 AND model_id = $2`
		args = []interface{}{userID, modelFilter}
	} else {
		query = `DELETE FROM ir_recent WHERE user_id = $1`
		args = []interface{}{userID}
	}

	result, err := r.dbPool.Exec(ctx, query, args...)
	if err != nil {
		log.Error().Err(err).Msg("Failed to clear recent records")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to clear recent records",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"deleted": result.RowsAffected(),
		"success": true,
	})
}

// DeleteRecentRecord deletes a specific recent record
func (r *Router) DeleteRecentRecord(c *gin.Context) {
	ctx := c.Request.Context()

	// Get current user ID
	userID, ok := r.getCurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Authentication required",
		})
		return
	}

	// Get record ID from URL
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid record ID",
		})
		return
	}

	// Delete the record (only if owned by user)
	query := `DELETE FROM ir_recent WHERE id = $1 AND user_id = $2`
	result, err := r.dbPool.Exec(ctx, query, id, userID)
	if err != nil {
		log.Error().Err(err).Msg("Failed to delete recent record")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to delete recent record",
		})
		return
	}

	if result.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Record not found",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
	})
}

// getCurrentUserID gets the current user ID from context
func (r *Router) getCurrentUserID(c *gin.Context) (int64, bool) {
	// Try security context first
	userID, ok := security.GetUserID(c.Request.Context())
	if ok && userID > 0 {
		return userID, true
	}

	// Fallback: check gin context
	// Check "uid" first (standard from AuthMiddleware)
	if uid, exists := c.Get("uid"); exists {
		switch v := uid.(type) {
		case int64:
			return v, true
		case int:
			return int64(v), true
		case float64:
			return int64(v), true
		}
	}
	// Legacy check for "user_id"
	if uid, exists := c.Get("user_id"); exists {
		switch v := uid.(type) {
		case int64:
			return v, true
		case int:
			return int64(v), true
		case float64:
			return int64(v), true
		}
	}

	return 0, false
}

// getRecordName fetches the name/display name for a record
func (r *Router) getRecordName(ctx context.Context, modelName string, resID int64) string {
	model, ok := r.registry.Get(modelName)
	if !ok {
		return ""
	}

	// Try to fetch the name field
	query := `SELECT COALESCE(name, '') FROM ` + model.Table() + ` WHERE id = $1`
	var name string
	err := r.dbPool.QueryRow(ctx, query, resID).Scan(&name)
	if err != nil {
		if err != sql.ErrNoRows {
			log.Debug().Err(err).Str("model", modelName).Int64("id", resID).Msg("Failed to fetch record name")
		}
		return ""
	}
	return name
}
