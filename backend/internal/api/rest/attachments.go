package rest

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/buya-v/godo/internal/attachment"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// errAttachmentNotFound is the one answer for an attachment that does not
// exist and for one the caller may not see, so a denial reveals nothing.
var errAttachmentNotFound = fmt.Errorf("attachment not found")

// attachmentAction is what a caller wants to do with an attachment.
type attachmentAction int

const (
	attachmentRead attachmentAction = iota
	attachmentDelete
)

// parentReadable reports whether the caller can read record resID of resModel.
// It goes through readableRecordIDs, i.e. operations.Search with the request
// context: that applies the caller's record rules (ApplyRecordRules, skipped
// only for a superuser) and the request environment's Organisation scope
// (AddOrganisationScopeDomainForModel), with archived records still visible.
// An unknown model or a lookup error is "not readable" (fail closed).
func (r *Router) parentReadable(ctx context.Context, resModel string, resID int64) (bool, error) {
	if resModel == "" || resID <= 0 {
		return false, nil
	}
	ids, err := r.readableRecordIDs(ctx, resModel, []int64{resID})
	if err != nil {
		return false, err
	}
	return len(ids) == 1 && ids[0] == resID, nil
}

// hasAttachmentModelAccess is checkPermission without its 403 response, so a
// denial on an attachment can answer 404. Without a security service in the
// context it defers to checkPermission (its development/test bypass, else a
// 500), and responded reports that a response was written.
func (r *Router) hasAttachmentModelAccess(c *gin.Context, model string, permission security.Permission) (allowed bool, responded bool) {
	ctx := c.Request.Context()
	service, hasSecurity := security.FromContext(ctx)
	if !hasSecurity || security.IsSuperuser(ctx) {
		if r.checkPermission(ctx, c, model, permission) {
			return true, false
		}
		return false, true
	}
	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		return false, false
	}
	allowed, err := service.CheckAccess(ctx, model, permission, userID)
	if err != nil {
		log.Error().Err(err).Str("model", model).Int64("user_id", userID).Msg("Failed to check attachment access")
		r.respondWithError(c, http.StatusInternalServerError, fmt.Errorf("failed to check permissions"))
		return false, true
	}
	return allowed, false
}

// authorizeAttachment decides whether the caller may read (metadata, content)
// or delete att, and writes the response and returns false when not.
//
//   - A public attachment, or a read carrying the attachment's access_token
//     (the share link, compared in constant time against the token read by
//     the direct SQL lookup in attachment.GetByID), is readable by anyone.
//   - An attachment with a parent (res_model and res_id set) needs the parent
//     to be readable by the caller through record rules and Organisation scope
//     (parentReadable) plus read on the parent model; delete also needs write
//     and unlink on the parent model. A hidden parent answers 404.
//   - A parentless attachment (no res_id) needs the model ACL it needed before
//     (read, or unlink to delete, on res_model, or ir.attachment when there is
//     none) and the caller must have created it (create_uid); a superuser may
//     act on any.
//
// Every denial that would reveal the attachment answers 404, like a missing id.
func (r *Router) authorizeAttachment(c *gin.Context, att *attachment.Attachment, action attachmentAction) bool {
	ctx := c.Request.Context()
	notFound := func() bool {
		r.respondWithError(c, http.StatusNotFound, errAttachmentNotFound)
		return false
	}

	if action == attachmentRead {
		if att.Public {
			return true
		}
		token := c.Query("access_token")
		if token != "" && att.AccessToken != "" && subtle.ConstantTimeCompare([]byte(token), []byte(att.AccessToken)) == 1 {
			return true
		}
	}

	if att.ResID == 0 {
		aclModel := att.ResModel
		if aclModel == "" {
			aclModel = "ir.attachment"
		}
		permission := security.PermRead
		if action == attachmentDelete {
			permission = security.PermUnlink
		}
		allowed, responded := r.hasAttachmentModelAccess(c, aclModel, permission)
		if responded {
			return false
		}
		if !allowed {
			return notFound()
		}
		if security.IsSuperuser(ctx) {
			return true
		}
		if _, hasSecurity := security.FromContext(ctx); !hasSecurity {
			// No security context: checkPermission above already decided
			// (development/test bypass); there is no caller to compare.
			return true
		}
		userID, _ := security.GetUserID(ctx)
		if userID <= 0 || att.CreateUID != userID {
			return notFound()
		}
		return true
	}

	if att.ResModel == "" {
		// A res_id without a model names no record: nothing to check against.
		if security.IsSuperuser(ctx) {
			return true
		}
		return notFound()
	}

	allowed, responded := r.hasAttachmentModelAccess(c, att.ResModel, security.PermRead)
	if responded {
		return false
	}
	if !allowed {
		return notFound()
	}
	readable, err := r.parentReadable(ctx, att.ResModel, att.ResID)
	if err != nil {
		log.Error().Err(err).Int64("attachment_id", att.ID).Str("res_model", att.ResModel).Msg("Failed to resolve attachment parent; denying")
		return notFound()
	}
	if !readable {
		return notFound()
	}
	if action == attachmentDelete {
		// The parent is visible, so a 403 here reveals nothing new.
		if !r.checkPermission(ctx, c, att.ResModel, security.PermWrite) {
			return false
		}
		if !r.checkPermission(ctx, c, att.ResModel, security.PermUnlink) {
			return false
		}
	}
	return true
}

// loadAttachment parses the :attachmentId parameter and loads the attachment;
// it writes the response and returns nil when it cannot.
func (r *Router) loadAttachment(c *gin.Context) (*attachment.AttachmentService, *attachment.Attachment) {
	id, err := strconv.ParseInt(c.Param("attachmentId"), 10, 64)
	if err != nil {
		r.respondWithError(c, http.StatusBadRequest, fmt.Errorf("invalid attachment ID: %w", err))
		return nil, nil
	}
	attService := attachment.GetAttachmentServiceOrNil()
	if attService == nil {
		r.respondWithError(c, http.StatusInternalServerError, fmt.Errorf("attachment service not initialized"))
		return nil, nil
	}
	att, err := attService.GetByID(c.Request.Context(), id)
	if err != nil {
		r.respondWithError(c, http.StatusNotFound, errAttachmentNotFound)
		return nil, nil
	}
	return attService, att
}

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

	// Every listed attachment shares this one parent, so one ORM search
	// (record rules + Organisation scope) decides for the whole list. A parent
	// the caller cannot read, or that does not exist, answers 404.
	readable, err := r.parentReadable(ctx, model, id)
	if err != nil {
		log.Error().Err(err).Str("res_model", model).Int64("res_id", id).Msg("Failed to resolve attachment parent; denying")
	}
	if err != nil || !readable {
		r.respondWithError(c, http.StatusNotFound, fmt.Errorf("record not found"))
		return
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

	// The parent must be a record the caller can read (record rules and
	// Organisation scope); otherwise 404, as for the other attachment routes.
	readable, err := r.parentReadable(ctx, model, id)
	if err != nil {
		log.Error().Err(err).Str("res_model", model).Int64("res_id", id).Msg("Failed to resolve attachment parent; denying")
	}
	if err != nil || !readable {
		r.respondWithError(c, http.StatusNotFound, fmt.Errorf("record not found"))
		return
	}
	ownerID, _ := security.GetUserID(ctx)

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
			CreateUID:   ownerID,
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
		CreateUID:   ownerID,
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
	_, att := r.loadAttachment(c)
	if att == nil {
		return
	}
	if !r.authorizeAttachment(c, att, attachmentRead) {
		return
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
	attService, att := r.loadAttachment(c)
	if att == nil {
		return
	}
	if !r.authorizeAttachment(c, att, attachmentRead) {
		return
	}

	// Handle URL type
	if att.Type == "url" && att.URL != "" {
		c.Redirect(302, att.URL)
		return
	}

	// Get file data
	data, err := attService.GetData(ctx, att.ID)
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
	attService, att := r.loadAttachment(c)
	if att == nil {
		return
	}
	if !r.authorizeAttachment(c, att, attachmentDelete) {
		return
	}

	if err := attService.Delete(ctx, att.ID); err != nil {
		r.respondWithError(c, 500, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "attachment deleted",
		"id":      att.ID,
	})
}
