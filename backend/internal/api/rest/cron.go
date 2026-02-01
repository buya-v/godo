package rest

import (
	"fmt"
	"strconv"

	"github.com/buya-v/godo/internal/cron"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
)

// SetupCronRoutes sets up routes for scheduled actions
func (r *Router) SetupCronRoutes() {
	api := r.engine.Group("/api/v1/cron")
	{
		api.GET("", r.ListCronJobs)
		api.GET("/:id", r.GetCronJob)
		api.POST("/:id/trigger", r.TriggerCronJob)
	}
}

// ListCronJobs returns all cron jobs
func (r *Router) ListCronJobs(c *gin.Context) {
	ctx := c.Request.Context()

	// Only superuser can view cron jobs
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.cron", security.PermRead) {
			return
		}
	}

	scheduler := cron.GetSchedulerOrNil()
	if scheduler == nil {
		r.respondWithError(c, 500, fmt.Errorf("cron scheduler not initialized"))
		return
	}

	jobs, err := scheduler.ListJobs(ctx)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	records := make([]map[string]interface{}, 0, len(jobs))
	for _, job := range jobs {
		record := map[string]interface{}{
			"id":              job.ID,
			"name":            job.Name,
			"model_name":      job.ModelName,
			"code":            job.Code,
			"interval_number": job.IntervalNumber,
			"interval_type":   job.IntervalType,
			"numbercall":      job.NumberCall,
			"nextcall":        job.NextCall,
			"priority":        job.Priority,
			"active":          job.Active,
		}
		if job.LastCall != nil {
			record["lastcall"] = *job.LastCall
		}
		if job.CronExpression != "" {
			record["cron_expression"] = job.CronExpression
		}
		if job.UserID != nil {
			record["user_id"] = *job.UserID
		}
		records = append(records, record)
	}

	c.JSON(200, gin.H{
		"model":   "ir.cron",
		"count":   len(records),
		"records": records,
	})
}

// GetCronJob retrieves a single cron job
func (r *Router) GetCronJob(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid ID: %w", err))
		return
	}

	// Check permission
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, "ir.cron", security.PermRead) {
			return
		}
	}

	scheduler := cron.GetSchedulerOrNil()
	if scheduler == nil {
		r.respondWithError(c, 500, fmt.Errorf("cron scheduler not initialized"))
		return
	}

	job, err := scheduler.GetJob(ctx, id)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	record := map[string]interface{}{
		"id":              job.ID,
		"name":            job.Name,
		"model_name":      job.ModelName,
		"code":            job.Code,
		"interval_number": job.IntervalNumber,
		"interval_type":   job.IntervalType,
		"numbercall":      job.NumberCall,
		"doall":           job.DoAll,
		"nextcall":        job.NextCall,
		"priority":        job.Priority,
		"active":          job.Active,
	}
	if job.LastCall != nil {
		record["lastcall"] = *job.LastCall
	}
	if job.CronExpression != "" {
		record["cron_expression"] = job.CronExpression
	}
	if job.UserID != nil {
		record["user_id"] = *job.UserID
	}

	c.JSON(200, record)
}

// TriggerCronJob manually triggers a cron job
func (r *Router) TriggerCronJob(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid ID: %w", err))
		return
	}

	// Only superuser can trigger cron jobs
	if !security.IsSuperuser(ctx) {
		r.respondWithError(c, 403, fmt.Errorf("only superuser can trigger cron jobs"))
		return
	}

	scheduler := cron.GetSchedulerOrNil()
	if scheduler == nil {
		r.respondWithError(c, 500, fmt.Errorf("cron scheduler not initialized"))
		return
	}

	if err := scheduler.TriggerJob(ctx, id); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "job triggered",
		"id":      id,
	})
}
