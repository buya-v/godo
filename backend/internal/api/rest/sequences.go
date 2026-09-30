package rest

import (
	"fmt"
	"strconv"

	"github.com/buya-v/godo/internal/security"
	"github.com/buya-v/godo/internal/sequence"

	"github.com/gin-gonic/gin"
)

// SetupSequenceRoutes sets up routes for number sequences
func (r *Router) SetupSequenceRoutes() {
	api := r.engine.Group("/api/v1/sequence")
	{
		api.GET("", r.ListSequences)
		api.GET("/:code", r.GetSequence)
		api.POST("/:code/next", r.NextSequence)
		api.POST("/:code/reset", r.ResetSequence)
	}
}

// ListSequences returns all sequences
func (r *Router) ListSequences(c *gin.Context) {
	ctx := c.Request.Context()

	// Check read permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.sequence", security.PermRead) {
			return
		}
	}

	seqService := sequence.GetSequenceServiceOrNil()
	if seqService == nil {
		r.respondWithError(c, 500, fmt.Errorf("sequence service not initialized"))
		return
	}

	sequences, err := seqService.ListSequences(ctx)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Convert to map format for JSON response
	records := make([]map[string]interface{}, 0, len(sequences))
	for _, seq := range sequences {
		record := map[string]interface{}{
			"id":               seq.ID,
			"name":             seq.Name,
			"code":             seq.Code,
			"prefix":           seq.Prefix,
			"suffix":           seq.Suffix,
			"padding":          seq.Padding,
			"number_next":      seq.NumberNext,
			"number_increment": seq.NumberIncrement,
			"use_date_range":   seq.UseDateRange,
			"active":           seq.Active,
		}
		if seq.OrganisationID != nil {
			record["company_id"] = *seq.OrganisationID
		}
		records = append(records, record)
	}

	c.JSON(200, gin.H{
		"model":   "ir.sequence",
		"count":   len(records),
		"records": records,
	})
}

// GetSequence retrieves a single sequence by code
func (r *Router) GetSequence(c *gin.Context) {
	ctx := c.Request.Context()
	code := c.Param("code")

	// Check read permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.sequence", security.PermRead) {
			return
		}
	}

	seqService := sequence.GetSequenceServiceOrNil()
	if seqService == nil {
		r.respondWithError(c, 500, fmt.Errorf("sequence service not initialized"))
		return
	}

	seq, err := seqService.GetSequence(ctx, code)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	record := map[string]interface{}{
		"id":               seq.ID,
		"name":             seq.Name,
		"code":             seq.Code,
		"prefix":           seq.Prefix,
		"suffix":           seq.Suffix,
		"padding":          seq.Padding,
		"number_next":      seq.NumberNext,
		"number_increment": seq.NumberIncrement,
		"use_date_range":   seq.UseDateRange,
		"active":           seq.Active,
	}
	if seq.OrganisationID != nil {
		record["company_id"] = *seq.OrganisationID
	}

	c.JSON(200, record)
}

// NextSequence generates the next number for a sequence
func (r *Router) NextSequence(c *gin.Context) {
	ctx := c.Request.Context()
	code := c.Param("code")

	// Check write permission (generating a number modifies the sequence)
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.sequence", security.PermWrite) {
			return
		}
	}

	seqService := sequence.GetSequenceServiceOrNil()
	if seqService == nil {
		r.respondWithError(c, 500, fmt.Errorf("sequence service not initialized"))
		return
	}

	// Check for company_id in request body or query
	var companyID *int64
	if companyIDStr := c.Query("company_id"); companyIDStr != "" {
		if id, err := strconv.ParseInt(companyIDStr, 10, 64); err == nil {
			companyID = &id
		}
	}

	var number string
	var err error
	if companyID != nil {
		number, err = seqService.NextByCodeForOrganisation(ctx, code, companyID)
	} else {
		number, err = seqService.NextByCode(ctx, code)
	}

	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"code":   code,
		"number": number,
	})
}

// ResetSequenceRequest is the request body for resetting a sequence
type ResetSequenceRequest struct {
	NumberNext int64 `json:"number_next" binding:"required"`
}

// ResetSequence resets a sequence to a specific number
func (r *Router) ResetSequence(c *gin.Context) {
	ctx := c.Request.Context()
	code := c.Param("code")

	// Only superuser can reset sequences
	if !security.IsSuperuser(ctx) {
		r.respondWithError(c, 403, fmt.Errorf("only superuser can reset sequences"))
		return
	}

	var req ResetSequenceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid request: %w", err))
		return
	}

	if req.NumberNext < 1 {
		r.respondWithError(c, 400, fmt.Errorf("number_next must be at least 1"))
		return
	}

	seqService := sequence.GetSequenceServiceOrNil()
	if seqService == nil {
		r.respondWithError(c, 500, fmt.Errorf("sequence service not initialized"))
		return
	}

	if err := seqService.ResetSequence(ctx, code, req.NumberNext); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message":     "sequence reset successfully",
		"code":        code,
		"number_next": req.NumberNext,
	})
}
