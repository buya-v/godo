package rest

import (
	"encoding/base64"
	"fmt"
	"io"
	"strconv"

	"github.com/buya-v/godo/internal/attachment"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
)

// SetupAttachmentRoutes sets up routes for file attachments
// Note: Direct attachment operations (/attachments/:id) are registered in the main router
// to ensure proper route precedence. This function only registers model-specific routes.
func (r *Router) SetupAttachmentRoutes() {
	api := r.engine.Group("/api/v1")
	{
		// Model-specific attachments - these don't conflict with /:model because
		// they have 3 path segments (/:model/:id/attachments) vs 1 (/:model)
		api.GET("/:model/:id/attachments", r.ListModelAttachments)
		api.POST("/:model/:id/attachments", r.UploadModelAttachment)
	}
}

// ListModelAttachments lists attachments for a specific record
func (r *Router) ListModelAttachments(c *gin.Context) {
	ctx := c.Request.Context()
	model := c.Param("model")
	idStr := c.Param("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid ID: %w", err))
		return
	}

	// Check read permission on the model
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, model, security.PermRead) {
			return
		}
	}

	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, 500, fmt.Errorf("attachment service not initialized"))
		return
	}

	attachments, err := attService.GetByResource(ctx, model, id)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Convert to map format
	records := make([]map[string]interface{}, 0, len(attachments))
	for _, att := range attachments {
		record := map[string]interface{}{
			"id":          att.ID,
			"name":        att.Name,
			"type":        att.Type,
			"file_size":   att.FileSize,
			"mimetype":    att.Mimetype,
			"public":      att.Public,
			"create_date": att.CreatedAt,
		}
		if att.Description != "" {
			record["description"] = att.Description
		}
		records = append(records, record)
	}

	c.JSON(200, gin.H{
		"model":   model,
		"res_id":  id,
		"count":   len(records),
		"records": records,
	})
}

// UploadModelAttachment uploads an attachment for a specific record
func (r *Router) UploadModelAttachment(c *gin.Context) {
	ctx := c.Request.Context()
	model := c.Param("model")
	idStr := c.Param("id")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid ID: %w", err))
		return
	}

	// Check write permission on the model
	if !security.IsSuperuser(ctx) {
		if !r.checkPermission(ctx, c, model, security.PermWrite) {
			return
		}
	}

	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, 500, fmt.Errorf("attachment service not initialized"))
		return
	}

	// Check content type
	contentType := c.ContentType()

	if contentType == "application/json" {
		// JSON upload with base64-encoded data
		var req struct {
			Name        string `json:"name" binding:"required"`
			Datas       string `json:"datas"` // Base64-encoded
			URL         string `json:"url"`
			Description string `json:"description"`
			Public      bool   `json:"public"`
		}

		if err := c.ShouldBindJSON(&req); err != nil {
			r.respondWithError(c, 400, fmt.Errorf("invalid request: %w", err))
			return
		}

		att := &attachment.Attachment{
			Name:        req.Name,
			ResModel:    model,
			ResID:       id,
			Description: req.Description,
			Public:      req.Public,
		}

		if req.URL != "" {
			att.Type = "url"
			att.URL = req.URL
		} else if req.Datas != "" {
			att.Type = "binary"
			data, err := base64.StdEncoding.DecodeString(req.Datas)
			if err != nil {
				r.respondWithError(c, 400, fmt.Errorf("invalid base64 data: %w", err))
				return
			}
			att.Datas = data
			att.Mimetype = attachment.DetectMimetype(req.Name)
		} else {
			r.respondWithError(c, 400, fmt.Errorf("either datas or url is required"))
			return
		}

		attachmentID, err := attService.Create(ctx, att)
		if err != nil {
			r.respondWithError(c, 500, err)
			return
		}

		c.JSON(201, gin.H{
			"id":      attachmentID,
			"name":    att.Name,
			"message": "attachment created",
		})
		return
	}

	// Multipart form upload
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("no file provided: %w", err))
		return
	}
	defer file.Close()

	// Read file data
	data, err := io.ReadAll(file)
	if err != nil {
		r.respondWithError(c, 500, fmt.Errorf("failed to read file: %w", err))
		return
	}

	name := header.Filename
	if nameParam := c.PostForm("name"); nameParam != "" {
		name = nameParam
	}

	att := &attachment.Attachment{
		Name:        name,
		Type:        "binary",
		ResModel:    model,
		ResID:       id,
		Datas:       data,
		Mimetype:    header.Header.Get("Content-Type"),
		Description: c.PostForm("description"),
		Public:      c.PostForm("public") == "true",
	}

	if att.Mimetype == "" {
		att.Mimetype = attachment.DetectMimetype(name)
	}

	attachmentID, err := attService.Create(ctx, att)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(201, gin.H{
		"id":        attachmentID,
		"name":      att.Name,
		"file_size": att.FileSize,
		"mimetype":  att.Mimetype,
		"message":   "attachment created",
	})
}

// GetAttachment retrieves attachment metadata
func (r *Router) GetAttachment(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("attachmentId")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid attachment ID: %w", err))
		return
	}

	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, 500, fmt.Errorf("attachment service not initialized"))
		return
	}

	att, err := attService.GetByID(ctx, id)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	// Check access (public attachments or authenticated users with model access)
	if !att.Public && !security.IsSuperuser(ctx) {
		// Check access token if provided
		token := c.Query("access_token")
		if token != "" && token == att.AccessToken {
			// Token matches, allow access
		} else if att.ResModel != "" {
			// Check model access
			if !r.checkPermission(ctx, c, att.ResModel, security.PermRead) {
				return
			}
		} else {
			r.respondWithError(c, 403, fmt.Errorf("access denied"))
			return
		}
	}

	c.JSON(200, gin.H{
		"id":          att.ID,
		"name":        att.Name,
		"type":        att.Type,
		"res_model":   att.ResModel,
		"res_id":      att.ResID,
		"file_size":   att.FileSize,
		"mimetype":    att.Mimetype,
		"description": att.Description,
		"public":      att.Public,
		"create_date": att.CreatedAt,
		"write_date":  att.UpdatedAt,
	})
}

// DownloadAttachment downloads attachment file
func (r *Router) DownloadAttachment(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("attachmentId")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid attachment ID: %w", err))
		return
	}

	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, 500, fmt.Errorf("attachment service not initialized"))
		return
	}

	att, err := attService.GetByID(ctx, id)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	// Check access
	if !att.Public && !security.IsSuperuser(ctx) {
		token := c.Query("access_token")
		if token != "" && token == att.AccessToken {
			// Token matches
		} else if att.ResModel != "" {
			if !r.checkPermission(ctx, c, att.ResModel, security.PermRead) {
				return
			}
		} else {
			r.respondWithError(c, 403, fmt.Errorf("access denied"))
			return
		}
	}

	// Handle URL type
	if att.Type == "url" && att.URL != "" {
		c.Redirect(302, att.URL)
		return
	}

	// Get file data
	data, err := attService.GetData(ctx, id)
	if err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	// Set headers for download
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", att.Name))
	c.Header("Content-Type", att.Mimetype)
	c.Header("Content-Length", strconv.FormatInt(int64(len(data)), 10))

	c.Data(200, att.Mimetype, data)
}

// DeleteAttachment deletes an attachment
func (r *Router) DeleteAttachment(c *gin.Context) {
	ctx := c.Request.Context()
	idStr := c.Param("attachmentId")

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		r.respondWithError(c, 400, fmt.Errorf("invalid attachment ID: %w", err))
		return
	}

	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, 500, fmt.Errorf("attachment service not initialized"))
		return
	}

	att, err := attService.GetByID(ctx, id)
	if err != nil {
		r.respondWithError(c, 404, err)
		return
	}

	// Check delete permission
	if !security.IsSuperuser(ctx) {
		if att.ResModel != "" {
			if !r.checkPermission(ctx, c, att.ResModel, security.PermUnlink) {
				return
			}
		} else {
			if !r.checkPermission(ctx, c, "ir.attachment", security.PermUnlink) {
				return
			}
		}
	}

	if err := attService.Delete(ctx, id); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "attachment deleted",
		"id":      id,
	})
}
