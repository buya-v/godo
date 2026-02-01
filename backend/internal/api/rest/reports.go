package rest

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/report"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
)

// SetupReportRoutes sets up routes for report generation
func (r *Router) SetupReportRoutes() {
	api := r.engine.Group("/api/v1/report")
	{
		api.GET("/:id", r.GetReportInfo)
		api.POST("/:id/generate", r.GenerateReport)
	}
}

// GetReportInfo returns report metadata
func (r *Router) GetReportInfo(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid report ID: %w", err))
		return
	}

	// Check permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.actions.report", security.PermRead) {
			return
		}
	}

	// Get report from database
	var name, model, reportType, reportName, bindingModel, bindingType string
	var multi, active bool
	err = r.dbPool.QueryRow(ctx, `
		SELECT name, model, COALESCE(report_type, 'pdf'), COALESCE(report_name, ''),
		       COALESCE(multi, FALSE), COALESCE(binding_model, ''), COALESCE(binding_type, ''),
		       COALESCE(active, TRUE)
		FROM ir_actions_report
		WHERE id = $1
	`, id).Scan(&name, &model, &reportType, &reportName, &multi, &bindingModel, &bindingType, &active)
	if err != nil {
		r.respondWithError(c, 404, fmt.Errorf("report not found"))
		return
	}

	c.JSON(200, gin.H{
		"id":            id,
		"name":          name,
		"model":         model,
		"report_type":   reportType,
		"report_name":   reportName,
		"multi":         multi,
		"binding_model": bindingModel,
		"binding_type":  bindingType,
		"active":        active,
	})
}

// GenerateReportRequest is the request for report generation
type GenerateReportRequest struct {
	IDs []int64 `json:"ids" binding:"required"`
}

// GenerateReport generates a report for the specified records
func (r *Router) GenerateReport(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("id")

	reportID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid report ID: %w", err))
		return
	}

	// Parse request
	var req GenerateReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// Try query params
		idsStr := c.Query("ids")
		if idsStr != "" {
			for _, idPart := range strings.Split(idsStr, ",") {
				if id, err := strconv.ParseInt(strings.TrimSpace(idPart), 10, 64); err == nil {
					req.IDs = append(req.IDs, id)
				}
			}
		}
	}

	if len(req.IDs) == 0 {
		r.respondWithError(c, 400, fmt.Errorf("no record IDs provided"))
		return
	}

	// Check permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.actions.report", security.PermRead) {
			return
		}
	}

	engine := report.GetReportEngineOrNil()
	if engine == nil {
		r.respondWithError(c, 500, fmt.Errorf("report engine not initialized"))
		return
	}

	result, err := engine.Generate(ctx, reportID, req.IDs)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Set response headers
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", result.Filename))
	c.Header("Content-Type", result.ContentType)
	c.Header("Content-Length", strconv.Itoa(len(result.Content)))

	c.Data(200, result.ContentType, result.Content)
}
