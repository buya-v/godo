package rest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// SavedFilter represents a user's saved search filter
type SavedFilter struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	ModelID   string          `json:"model_id"`
	Domain    json.RawMessage `json:"domain,omitempty"`
	Context   json.RawMessage `json:"context,omitempty"`
	Sort      string          `json:"sort,omitempty"`
	UserID    *int64          `json:"user_id,omitempty"`
	IsDefault bool            `json:"is_default"`
	Active    bool            `json:"active"`
}

// CreateFilterRequest represents a request to create a saved filter
type CreateFilterRequest struct {
	Name      string          `json:"name" binding:"required"`
	ModelID   string          `json:"model_id" binding:"required"`
	Domain    json.RawMessage `json:"domain"`
	Context   json.RawMessage `json:"context"`
	Sort      string          `json:"sort"`
	IsDefault bool            `json:"is_default"`
	IsGlobal  bool            `json:"is_global"` // If true, user_id = NULL (shared filter)
}

// UpdateFilterRequest represents a request to update a saved filter
type UpdateFilterRequest struct {
	Name      *string          `json:"name"`
	Domain    *json.RawMessage `json:"domain"`
	Context   *json.RawMessage `json:"context"`
	Sort      *string          `json:"sort"`
	IsDefault *bool            `json:"is_default"`
	Active    *bool            `json:"active"`
}

// GetFilters returns saved filters for a model
func (r *Router) GetFilters(c *gin.Context) {
	modelID := c.Query("model_id")
	if modelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model_id is required"})
		return
	}

	// Get user ID from context
	userID, _ := c.Get("uid")
	uid, _ := userID.(int64)

	ctx := c.Request.Context()

	// Get user's filters and global filters for this model
	query := `
		SELECT id, name, model_id, domain, context, sort, user_id, is_default, active
		FROM ir_filters
		WHERE model_id = $1
		AND active = true
		AND (user_id = $2 OR user_id IS NULL)
		ORDER BY name
	`

	rows, err := r.dbPool.Query(ctx, query, modelID, uid)
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}
	defer rows.Close()

	filters := []SavedFilter{}
	for rows.Next() {
		var f SavedFilter
		var domain, context sql.NullString
		var userID sql.NullInt64

		err := rows.Scan(&f.ID, &f.Name, &f.ModelID, &domain, &context, &f.Sort, &userID, &f.IsDefault, &f.Active)
		if err != nil {
			r.respondWithError(c, http.StatusInternalServerError, err)
			return
		}

		if domain.Valid {
			f.Domain = json.RawMessage(domain.String)
		}
		if context.Valid {
			f.Context = json.RawMessage(context.String)
		}
		if userID.Valid {
			f.UserID = &userID.Int64
		}

		filters = append(filters, f)
	}

	c.JSON(http.StatusOK, gin.H{
		"filters": filters,
		"count":   len(filters),
	})
}

// CreateFilter creates a new saved filter
func (r *Router) CreateFilter(c *gin.Context) {
	var req CreateFilterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
	userID, _ := c.Get("uid")
	uid, _ := userID.(int64)

	ctx := c.Request.Context()
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference

	// Convert domain and context to strings for storage
	var domainStr, contextStr *string
	if len(req.Domain) > 0 {
		s := string(req.Domain)
		domainStr = &s
	}
	if len(req.Context) > 0 {
		s := string(req.Context)
		contextStr = &s
	}

	// Determine user_id (NULL for global filters)
	var filterUserID *int64
	if !req.IsGlobal {
		filterUserID = &uid
	}

	// Clearing any existing default and inserting the new filter are one unit
	// of work: the whole call runs in a single transaction like an Odoo RPC
	// call, so a failure after the default was cleared cannot leave the user
	// with no default filter and no replacement.
	var id int64
	err := r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		// If setting as default, clear other defaults for this user/model
		if req.IsDefault {
			if _, err := txPool.Exec(txCtx, `
				UPDATE ir_filters
				SET is_default = false, write_date = $1, write_uid = $2
				WHERE model_id = $3 AND (user_id = $4 OR ($4 IS NULL AND user_id IS NULL))
			`, now, uid, req.ModelID, filterUserID); err != nil {
				return err
			}
		}

		// Insert the new filter
		return txPool.QueryRow(txCtx, `
			INSERT INTO ir_filters (name, model_id, domain, context, sort, user_id, is_default, active, create_date, write_date, create_uid, write_uid)
			VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8, $8, $9, $9)
			RETURNING id
		`, req.Name, req.ModelID, domainStr, contextStr, req.Sort, filterUserID, req.IsDefault, now, uid).Scan(&id)
	})
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":      id,
		"message": "Filter created successfully",
	})
}

// UpdateFilter updates an existing saved filter
func (r *Router) UpdateFilter(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid filter id"})
		return
	}

	var req UpdateFilterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get user ID from context
	userID, _ := c.Get("uid")
	uid, _ := userID.(int64)

	ctx := c.Request.Context()
	now := time.Now().UTC() // timestamp columns hold UTC, as in the reference

	// Check if filter exists and user has access
	var filterUserID sql.NullInt64
	var modelID string
	err = r.dbPool.QueryRow(ctx, `
		SELECT user_id, model_id FROM ir_filters WHERE id = $1
	`, id).Scan(&filterUserID, &modelID)
	if err != nil {
		// pgx returns pgx.ErrNoRows (not database/sql.ErrNoRows) for an
		// empty result. Treat either form as an empty default filter.
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Filter not found"})
			return
		}
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	// Check access: user can edit their own filters or global filters (if admin)
	if filterUserID.Valid && filterUserID.Int64 != uid {
		c.JSON(http.StatusForbidden, gin.H{"error": "You can only edit your own filters"})
		return
	}

	// Build update query dynamically
	updates := []string{}
	args := []interface{}{}
	argNum := 1

	if req.Name != nil {
		updates = append(updates, "name = $"+strconv.Itoa(argNum))
		args = append(args, *req.Name)
		argNum++
	}
	if req.Domain != nil {
		updates = append(updates, "domain = $"+strconv.Itoa(argNum))
		args = append(args, string(*req.Domain))
		argNum++
	}
	if req.Context != nil {
		updates = append(updates, "context = $"+strconv.Itoa(argNum))
		args = append(args, string(*req.Context))
		argNum++
	}
	if req.Sort != nil {
		updates = append(updates, "sort = $"+strconv.Itoa(argNum))
		args = append(args, *req.Sort)
		argNum++
	}
	if req.IsDefault != nil {
		updates = append(updates, "is_default = $"+strconv.Itoa(argNum))
		args = append(args, *req.IsDefault)
		argNum++
	}
	if req.Active != nil {
		updates = append(updates, "active = $"+strconv.Itoa(argNum))
		args = append(args, *req.Active)
		argNum++
	}

	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No fields to update"})
		return
	}

	// Add write_date and write_uid
	updates = append(updates, "write_date = $"+strconv.Itoa(argNum))
	args = append(args, now)
	argNum++

	updates = append(updates, "write_uid = $"+strconv.Itoa(argNum))
	args = append(args, uid)
	argNum++

	// Add id to args
	args = append(args, id)

	query := "UPDATE ir_filters SET " + joinStrings(updates, ", ") + " WHERE id = $" + strconv.Itoa(argNum)

	// Clearing the previous default and applying the update are one unit of
	// work: a failure between them must not leave the model without a default
	// filter (or with two).
	err = r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		if req.IsDefault != nil && *req.IsDefault {
			if _, err := txPool.Exec(txCtx, `
				UPDATE ir_filters
				SET is_default = false, write_date = $1, write_uid = $2
				WHERE model_id = $3 AND id != $4 AND (user_id = $5 OR ($5 IS NULL AND user_id IS NULL))
			`, now, uid, modelID, id, filterUserID); err != nil {
				return err
			}
		}
		_, err := txPool.Exec(txCtx, query, args...)
		return err
	})
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Filter updated successfully"})
}

// DeleteFilter deletes a saved filter
func (r *Router) DeleteFilter(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid filter id"})
		return
	}

	// Get user ID from context
	userID, _ := c.Get("uid")
	uid, _ := userID.(int64)

	ctx := c.Request.Context()

	// Check if filter exists and user has access
	var filterUserID sql.NullInt64
	err = r.dbPool.QueryRow(ctx, `
		SELECT user_id FROM ir_filters WHERE id = $1
	`, id).Scan(&filterUserID)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Filter not found"})
			return
		}
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	// Check access: user can delete their own filters
	if filterUserID.Valid && filterUserID.Int64 != uid {
		c.JSON(http.StatusForbidden, gin.H{"error": "You can only delete your own filters"})
		return
	}

	// Delete the filter
	err = r.runInTransaction(ctx, func(txCtx context.Context, txPool *db.Pool) error {
		_, err := txPool.Exec(txCtx, `DELETE FROM ir_filters WHERE id = $1`, id)
		return err
	})
	if err != nil {
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Filter deleted successfully"})
}

// GetDefaultFilter returns the default filter for a model (if any)
func (r *Router) GetDefaultFilter(c *gin.Context) {
	modelID := c.Query("model_id")
	if modelID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "model_id is required"})
		return
	}

	// Get user ID from context
	userID, _ := c.Get("uid")
	uid, _ := userID.(int64)

	ctx := c.Request.Context()

	// Get user's default filter for this model
	query := `
		SELECT id, name, model_id, domain, context, sort, user_id, is_default, active
		FROM ir_filters
		WHERE model_id = $1
		AND is_default = true
		AND active = true
		AND (user_id = $2 OR user_id IS NULL)
		ORDER BY user_id NULLS LAST
		LIMIT 1
	`

	var f SavedFilter
	var domain, context sql.NullString
	var filterUserID sql.NullInt64

	err := r.dbPool.QueryRow(ctx, query, modelID, uid).Scan(
		&f.ID, &f.Name, &f.ModelID, &domain, &context, &f.Sort, &filterUserID, &f.IsDefault, &f.Active,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusOK, gin.H{"filter": nil})
			return
		}
		r.respondWithError(c, http.StatusInternalServerError, err)
		return
	}

	if domain.Valid {
		f.Domain = json.RawMessage(domain.String)
	}
	if context.Valid {
		f.Context = json.RawMessage(context.String)
	}
	if filterUserID.Valid {
		f.UserID = &filterUserID.Int64
	}

	c.JSON(http.StatusOK, gin.H{"filter": f})
}

// joinStrings joins strings with a separator
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += sep + strs[i]
	}
	return result
}

// SetupFilterRoutes sets up saved filter routes
func (r *Router) SetupFilterRoutes() {
	api := r.engine.Group("/api/v1/filters")
	{
		api.GET("", r.GetFilters)
		api.GET("/default", r.GetDefaultFilter)
		api.POST("", r.CreateFilter)
		api.PUT("/:id", r.UpdateFilter)
		api.DELETE("/:id", r.DeleteFilter)
	}
}
