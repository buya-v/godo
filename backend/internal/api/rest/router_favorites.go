package rest

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// Favorite represents a user's favorite/starred record
type Favorite struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	ResModel  string    `json:"res_model"`
	ResID     int64     `json:"res_id"`
	ResName   string    `json:"res_name,omitempty"`
	CreatedAt time.Time `json:"create_date"`
	ModelName string    `json:"model_name,omitempty"` // Populated from model description
}

// SetupFavoritesRoutes sets up favorites routes
func (r *Router) SetupFavoritesRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/favorites", r.GetFavorites)
		api.POST("/favorites", r.AddFavorite)
		api.DELETE("/favorites", r.RemoveFavorite)
		api.GET("/favorites/check", r.CheckFavorite)
	}
}

// GetFavorites returns user's favorite records
func (r *Router) GetFavorites(c *gin.Context) {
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

	// Limit (default 50, max 100)
	limit := 50
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	// Build query
	query := `
		SELECT id, user_id, res_model, res_id, create_date
		FROM ir_favorite
		WHERE user_id = $1
	`
	args := []interface{}{userID}

	if modelFilter != "" {
		query += ` AND res_model = $2`
		args = append(args, modelFilter)
	}

	query += ` ORDER BY create_date DESC LIMIT ` + strconv.Itoa(limit)

	rows, err := r.dbPool.Query(ctx, query, args...)
	if err != nil {
		log.Error().Err(err).Msg("Failed to query favorites")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch favorites",
		})
		return
	}
	defer rows.Close()

	var favorites []Favorite
	for rows.Next() {
		var fav Favorite
		if err := rows.Scan(&fav.ID, &fav.UserID, &fav.ResModel, &fav.ResID, &fav.CreatedAt); err != nil {
			log.Error().Err(err).Msg("Failed to scan favorite")
			continue
		}

		// Add model description if available
		if model, ok := r.registry.Get(fav.ResModel); ok {
			fav.ModelName = model.Description()
		}

		// Fetch record name
		fav.ResName = r.getRecordName(ctx, fav.ResModel, fav.ResID)

		favorites = append(favorites, fav)
	}

	if favorites == nil {
		favorites = []Favorite{} // Return empty array instead of null
	}

	c.JSON(http.StatusOK, gin.H{
		"favorites": favorites,
		"count":     len(favorites),
	})
}

// AddFavorite adds a record to favorites
func (r *Router) AddFavorite(c *gin.Context) {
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
		ResModel string `json:"res_model" binding:"required"`
		ResID    int64  `json:"res_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request: res_model and res_id are required",
		})
		return
	}

	// Verify model exists
	if !r.registry.Exists(req.ResModel) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Unknown model: " + req.ResModel,
		})
		return
	}

	// Check user has read permission on the model
	if !r.hasPermissionSilent(ctx, req.ResModel, security.PermRead) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Access denied to model: " + req.ResModel,
		})
		return
	}

	// Insert the favorite (ignore if already exists)
	query := `
		INSERT INTO ir_favorite (user_id, res_model, res_id, create_date)
		VALUES ($1, $2, $3, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id, res_model, res_id) DO NOTHING
		RETURNING id
	`

	// The insert and the "already exists" fallback read run in one
	// transaction so the fallback cannot miss a row committed or removed
	// between the two statements.
	var id int64
	existing := false
	err := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		scanErr := txPool.QueryRow(txCtx, query, userID, req.ResModel, req.ResID).Scan(&id)
		if scanErr == nil {
			return nil
		}
		// ON CONFLICT DO NOTHING returns no row when the favorite already
		// exists; fetch its id instead.
		if scanErr.Error() != "no rows in result set" {
			return scanErr
		}
		existing = true
		existingQuery := `SELECT id FROM ir_favorite WHERE user_id = $1 AND res_model = $2 AND res_id = $3`
		return txPool.QueryRow(txCtx, existingQuery, userID, req.ResModel, req.ResID).Scan(&id)
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to add favorite")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to add favorite",
		})
		return
	}

	if existing {
		c.JSON(http.StatusOK, gin.H{
			"id":       id,
			"success":  true,
			"existing": true,
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      id,
		"success": true,
	})
}

// RemoveFavorite removes a record from favorites
func (r *Router) RemoveFavorite(c *gin.Context) {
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
		ResModel string `json:"res_model" binding:"required"`
		ResID    int64  `json:"res_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request: res_model and res_id are required",
		})
		return
	}

	// Delete the favorite
	query := `DELETE FROM ir_favorite WHERE user_id = $1 AND res_model = $2 AND res_id = $3`
	var deleted int64
	err := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		result, err := txPool.Exec(txCtx, query, userID, req.ResModel, req.ResID)
		if err != nil {
			return err
		}
		deleted = result.RowsAffected()
		return nil
	})
	if err != nil {
		log.Error().Err(err).Msg("Failed to remove favorite")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to remove favorite",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"deleted": deleted,
		"success": true,
	})
}

// CheckFavorite checks if a record is favorited
func (r *Router) CheckFavorite(c *gin.Context) {
	ctx := c.Request.Context()

	// Get current user ID
	userID, ok := r.getCurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Authentication required",
		})
		return
	}

	// Get model and ID from query params
	resModel := c.Query("res_model")
	resIDStr := c.Query("res_id")

	if resModel == "" || resIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "res_model and res_id query parameters are required",
		})
		return
	}

	resID, err := strconv.ParseInt(resIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid res_id",
		})
		return
	}

	// Check if exists
	query := `SELECT EXISTS(SELECT 1 FROM ir_favorite WHERE user_id = $1 AND res_model = $2 AND res_id = $3)`
	var isFavorite bool
	err = r.dbPool.QueryRow(ctx, query, userID, resModel, resID).Scan(&isFavorite)
	if err != nil {
		log.Error().Err(err).Msg("Failed to check favorite")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to check favorite status",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"is_favorite": isFavorite,
		"res_model":   resModel,
		"res_id":      resID,
	})
}
