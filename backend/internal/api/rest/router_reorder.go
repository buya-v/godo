package rest

import (
	"net/http"
	"strconv"

	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// ReorderRequest represents a request to reorder records
type ReorderRequest struct {
	// RecordIDs is the list of record IDs in their new order
	RecordIDs []int64 `json:"record_ids" binding:"required"`
	// SequenceField is the field name to update (default: "sequence")
	SequenceField string `json:"sequence_field"`
	// StartSequence is the starting sequence number (default: 10)
	StartSequence int `json:"start_sequence"`
	// Increment is the increment between sequence numbers (default: 10)
	Increment int `json:"increment"`
}

// Reorder updates the sequence of records based on their new order
func (r *Router) Reorder(c *gin.Context) {
	ctx := c.Request.Context()
	modelName := c.Param("model")

	// Check model exists
	if !r.registry.Exists(modelName) {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Model not found: " + modelName,
		})
		return
	}

	// Check write permission
	if !r.hasPermissionSilent(ctx, modelName, security.PermWrite) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Access denied: no write permission on " + modelName,
		})
		return
	}

	// Parse request
	var req ReorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid request: " + err.Error(),
		})
		return
	}

	// Set defaults
	sequenceField := req.SequenceField
	if sequenceField == "" {
		sequenceField = "sequence"
	}
	startSequence := req.StartSequence
	if startSequence == 0 {
		startSequence = 10
	}
	increment := req.Increment
	if increment == 0 {
		increment = 10
	}

	// Verify the sequence field exists in the model
	model, _ := r.registry.Get(modelName)
	tableName := model.Table()

	// Check if the sequence field exists by querying the table structure
	checkQuery := `
		SELECT column_name
		FROM information_schema.columns
		WHERE table_name = $1 AND column_name = $2
	`
	var columnName string
	err := r.dbPool.QueryRow(ctx, checkQuery, tableName, sequenceField).Scan(&columnName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Model " + modelName + " does not have a '" + sequenceField + "' field for ordering",
		})
		return
	}

	// Start a transaction
	tx, err := r.dbPool.Begin(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Failed to begin transaction for reorder")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to start transaction",
		})
		return
	}
	defer tx.Rollback(ctx)

	// Update sequence for each record
	updateQuery := `UPDATE ` + tableName + ` SET ` + sequenceField + ` = $1 WHERE id = $2`

	updatedCount := 0
	currentSequence := startSequence

	for _, recordID := range req.RecordIDs {
		result, err := tx.Exec(ctx, updateQuery, currentSequence, recordID)
		if err != nil {
			log.Error().Err(err).Int64("record_id", recordID).Msg("Failed to update sequence")
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to update record " + strconv.FormatInt(recordID, 10),
			})
			return
		}

		if result.RowsAffected() > 0 {
			updatedCount++
		}
		currentSequence += increment
	}

	// Commit transaction
	if err := tx.Commit(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to commit reorder transaction")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to commit changes",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":       true,
		"updated_count": updatedCount,
		"message":       "Successfully reordered " + strconv.Itoa(updatedCount) + " records",
	})
}
