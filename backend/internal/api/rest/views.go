package rest

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"

	"godo/internal/db"

	"github.com/gin-gonic/gin"
)

// ViewField represents a field in a view definition
type ViewField struct {
	Name     string  `json:"name"`
	Label    string  `json:"label,omitempty"`
	Type     string  `json:"type,omitempty"`
	Widget   string  `json:"widget,omitempty"`
	Optional *string `json:"optional,omitempty"` // nil = always show, "show" = optional default visible, "hide" = optional default hidden
	Visible  bool    `json:"visible"`            // computed based on optional + user preference
	Readonly bool    `json:"readonly,omitempty"`
	Required bool    `json:"required,omitempty"`
}

// ViewDefinition represents a complete view definition with fields
type ViewDefinition struct {
	ViewID      int         `json:"view_id"`
	Model       string      `json:"model"`
	Type        string      `json:"type"`
	Name        string      `json:"name"`
	Fields      []ViewField `json:"fields"`
	HasOptional bool        `json:"has_optional"` // true if view has any optional fields
}

// UserViewPreference represents user's column visibility preferences
type UserViewPreference struct {
	UserID        int      `json:"user_id"`
	ViewID        int      `json:"view_id"`
	VisibleFields []string `json:"visible_fields"` // field names that are visible
}

// SavePreferencesRequest is the request body for saving view preferences
type SavePreferencesRequest struct {
	VisibleFields []string `json:"visible_fields"`
}

// SetupViewRoutes registers view-related API routes on the router
func (r *Router) SetupViewRoutes() {
	api := r.engine.Group("/api/v1")
	{
		api.GET("/views/:model/:viewType", r.GetViewDefinition)
		api.POST("/views/:model/:viewType/preferences", r.SaveViewPreferences)
		api.DELETE("/views/:model/:viewType/preferences", r.ResetViewPreferences)
	}
}

// GetViewDefinition returns the view definition with user preferences merged
func (r *Router) GetViewDefinition(c *gin.Context) {
	model := c.Param("model")
	viewType := c.Param("viewType")

	// Get user ID from context (set by auth middleware as "uid")
	userID := int64(0)
	if uid, ok := c.Get("uid"); ok {
		switch v := uid.(type) {
		case int64:
			userID = v
		case int:
			userID = int64(v)
		case float64:
			userID = int64(v)
		}
	}

	ctx := c.Request.Context()

	// Get view definition
	viewDef, err := getViewDefinition(ctx, r.dbPool, model, viewType, int(userID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to get view definition: %v", err)})
		return
	}

	if viewDef == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "view not found"})
		return
	}

	c.JSON(http.StatusOK, viewDef)
}

// SaveViewPreferences saves user's view preferences
func (r *Router) SaveViewPreferences(c *gin.Context) {
	model := c.Param("model")
	viewType := c.Param("viewType")

	// Get user ID from context (set by auth middleware as "uid")
	userID := int64(0)
	if uid, ok := c.Get("uid"); ok {
		switch v := uid.(type) {
		case int64:
			userID = v
		case int:
			userID = int64(v)
		case float64:
			userID = int64(v)
		}
	}

	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	// Parse request body
	var req SavePreferencesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	ctx := c.Request.Context()

	// Get view ID
	viewID, err := getViewID(ctx, r.dbPool, model, viewType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to get view: %v", err)})
		return
	}

	if viewID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "view not found"})
		return
	}

	// Save preferences
	err = saveViewPreferences(ctx, r.dbPool, int(userID), viewID, req.VisibleFields)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to save preferences: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// ResetViewPreferences resets user's view preferences to default
func (r *Router) ResetViewPreferences(c *gin.Context) {
	model := c.Param("model")
	viewType := c.Param("viewType")

	// Get user ID from context (set by auth middleware as "uid")
	userID := int64(0)
	if uid, ok := c.Get("uid"); ok {
		switch v := uid.(type) {
		case int64:
			userID = v
		case int:
			userID = int64(v)
		case float64:
			userID = int64(v)
		}
	}

	if userID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	ctx := c.Request.Context()

	// Get view ID
	viewID, err := getViewID(ctx, r.dbPool, model, viewType)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to get view: %v", err)})
		return
	}

	if viewID == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "view not found"})
		return
	}

	// Delete preferences
	_, err = r.dbPool.Exec(ctx, `
		DELETE FROM ir_ui_view_custom
		WHERE user_id = $1 AND view_id = $2
	`, userID, viewID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("failed to reset preferences: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// getViewDefinition gets a view definition with user preferences merged
func getViewDefinition(ctx context.Context, pool *db.Pool, model, viewType string, userID int) (*ViewDefinition, error) {
	// Get the view from database
	var viewID int
	var viewName, arch string
	err := pool.QueryRow(ctx, `
		SELECT id, name, arch
		FROM ir_ui_view
		WHERE model = $1 AND type = $2 AND active = true
		ORDER BY priority ASC, id ASC
		LIMIT 1
	`, model, viewType).Scan(&viewID, &viewName, &arch)

	if err != nil {
		return nil, nil // View not found
	}

	// Parse fields from arch XML
	fields, err := parseViewFields(ctx, pool, model, arch, viewType)
	if err != nil {
		return nil, fmt.Errorf("failed to parse view fields: %w", err)
	}

	// Check if view has any optional fields
	hasOptional := false
	for _, f := range fields {
		if f.Optional != nil {
			hasOptional = true
			break
		}
	}

	// Get user preferences if user is authenticated
	var userPrefs *UserViewPreference
	if userID > 0 {
		userPrefs, err = getUserViewPreferences(ctx, pool, userID, viewID)
		if err != nil {
			// Log but don't fail - just use defaults
			userPrefs = nil
		}
	}

	// Apply visibility based on optional attribute and user preferences
	applyVisibility(fields, userPrefs)

	return &ViewDefinition{
		ViewID:      viewID,
		Model:       model,
		Type:        viewType,
		Name:        viewName,
		Fields:      fields,
		HasOptional: hasOptional,
	}, nil
}

// parseViewFields parses field elements from view arch XML
func parseViewFields(ctx context.Context, pool *db.Pool, model, arch, viewType string) ([]ViewField, error) {
	// Parse XML to extract field elements
	type xmlField struct {
		Name     string `xml:"name,attr"`
		Widget   string `xml:"widget,attr"`
		Optional string `xml:"optional,attr"`
		Readonly string `xml:"readonly,attr"`
		Required string `xml:"required,attr"`
		String   string `xml:"string,attr"` // Label override
	}

	// Wrap arch in a root element if needed for parsing
	archXML := arch
	if !strings.HasPrefix(strings.TrimSpace(arch), "<") {
		archXML = "<root>" + arch + "</root>"
	}

	// Parse to find all field elements
	decoder := xml.NewDecoder(strings.NewReader(archXML))
	var fields []ViewField
	fieldSet := make(map[string]bool) // Track unique fields

	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}

		switch elem := token.(type) {
		case xml.StartElement:
			if elem.Name.Local == "field" {
				var f xmlField
				for _, attr := range elem.Attr {
					switch attr.Name.Local {
					case "name":
						f.Name = attr.Value
					case "widget":
						f.Widget = attr.Value
					case "optional":
						f.Optional = attr.Value
					case "readonly":
						f.Readonly = attr.Value
					case "required":
						f.Required = attr.Value
					case "string":
						f.String = attr.Value
					}
				}

				// Skip duplicate fields and empty names
				if f.Name == "" || fieldSet[f.Name] {
					continue
				}
				fieldSet[f.Name] = true

				// Get field metadata from ir_model_fields
				fieldMeta, _ := getFieldMetadata(ctx, pool, model, f.Name)

				field := ViewField{
					Name:     f.Name,
					Label:    f.String,
					Widget:   f.Widget,
					Readonly: f.Readonly == "1" || f.Readonly == "true",
					Required: f.Required == "1" || f.Required == "true",
				}

				// Set optional attribute
				if f.Optional != "" {
					field.Optional = &f.Optional
				}

				// Use field metadata for label and type if not overridden
				if fieldMeta != nil {
					if field.Label == "" {
						field.Label = fieldMeta.Label
					}
					field.Type = fieldMeta.Type
					if !field.Required {
						field.Required = fieldMeta.Required
					}
				}

				// Default label to field name if still empty
				if field.Label == "" {
					field.Label = formatFieldLabel(f.Name)
				}

				fields = append(fields, field)
			}
		}
	}

	return fields, nil
}

// FieldMetadata holds field metadata from ir_model_fields
type FieldMetadata struct {
	Name     string
	Label    string
	Type     string
	Required bool
}

// getFieldMetadata gets field metadata from ir_model_fields
func getFieldMetadata(ctx context.Context, pool *db.Pool, model, fieldName string) (*FieldMetadata, error) {
	if pool == nil {
		return nil, nil // No database connection
	}

	var meta FieldMetadata
	err := pool.QueryRow(ctx, `
		SELECT name, COALESCE(field_description, name), ttype, COALESCE(required, false)
		FROM ir_model_fields
		WHERE model = $1 AND name = $2
	`, model, fieldName).Scan(&meta.Name, &meta.Label, &meta.Type, &meta.Required)

	if err != nil {
		return nil, err
	}

	return &meta, nil
}

// getUserViewPreferences gets user's view preferences
func getUserViewPreferences(ctx context.Context, pool *db.Pool, userID, viewID int) (*UserViewPreference, error) {
	var visibleFieldsJSON string
	err := pool.QueryRow(ctx, `
		SELECT visible_fields
		FROM ir_ui_view_custom
		WHERE user_id = $1 AND view_id = $2
	`, userID, viewID).Scan(&visibleFieldsJSON)

	if err != nil {
		return nil, err
	}

	var visibleFields []string
	if visibleFieldsJSON != "" {
		if err := json.Unmarshal([]byte(visibleFieldsJSON), &visibleFields); err != nil {
			return nil, err
		}
	}

	return &UserViewPreference{
		UserID:        userID,
		ViewID:        viewID,
		VisibleFields: visibleFields,
	}, nil
}

// saveViewPreferences saves user's view preferences
func saveViewPreferences(ctx context.Context, pool *db.Pool, userID, viewID int, visibleFields []string) error {
	visibleFieldsJSON, err := json.Marshal(visibleFields)
	if err != nil {
		return err
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO ir_ui_view_custom (user_id, view_id, visible_fields, created_at, updated_at)
		VALUES ($1, $2, $3, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id, view_id)
		DO UPDATE SET visible_fields = $3, updated_at = CURRENT_TIMESTAMP
	`, userID, viewID, string(visibleFieldsJSON))

	return err
}

// getViewID gets the view ID for a model and type
func getViewID(ctx context.Context, pool *db.Pool, model, viewType string) (int, error) {
	var viewID int
	err := pool.QueryRow(ctx, `
		SELECT id
		FROM ir_ui_view
		WHERE model = $1 AND type = $2 AND active = true
		ORDER BY priority ASC, id ASC
		LIMIT 1
	`, model, viewType).Scan(&viewID)

	if err != nil {
		return 0, nil // View not found
	}

	return viewID, nil
}

// applyVisibility applies visibility based on optional attribute and user preferences
func applyVisibility(fields []ViewField, userPrefs *UserViewPreference) {
	// Create a map of user's visible fields for quick lookup
	userVisible := make(map[string]bool)
	hasUserPrefs := userPrefs != nil && len(userPrefs.VisibleFields) > 0

	if hasUserPrefs {
		for _, f := range userPrefs.VisibleFields {
			userVisible[f] = true
		}
	}

	for i := range fields {
		field := &fields[i]

		if field.Optional == nil {
			// Not optional - always visible
			field.Visible = true
		} else if hasUserPrefs {
			// Use user preference
			field.Visible = userVisible[field.Name]
		} else {
			// Use default based on optional attribute
			field.Visible = *field.Optional == "show"
		}
	}
}

// formatFieldLabel converts field_name to Field Name
func formatFieldLabel(name string) string {
	// Replace underscores with spaces
	name = strings.ReplaceAll(name, "_", " ")

	// Capitalize first letter of each word
	words := strings.Fields(name)
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(string(word[0])) + word[1:]
		}
	}

	return strings.Join(words, " ")
}

// GetViewDefinitionByID gets a view definition by its ID (exported for use by other packages)
func GetViewDefinitionByID(ctx context.Context, pool *db.Pool, viewID int, userID int) (*ViewDefinition, error) {
	// Get the view from database
	var model, viewType, viewName, arch string
	err := pool.QueryRow(ctx, `
		SELECT model, type, name, arch
		FROM ir_ui_view
		WHERE id = $1 AND active = true
	`, viewID).Scan(&model, &viewType, &viewName, &arch)

	if err != nil {
		return nil, nil // View not found
	}

	// Parse fields from arch XML
	fields, err := parseViewFields(ctx, pool, model, arch, viewType)
	if err != nil {
		return nil, fmt.Errorf("failed to parse view fields: %w", err)
	}

	// Check if view has any optional fields
	hasOptional := false
	for _, f := range fields {
		if f.Optional != nil {
			hasOptional = true
			break
		}
	}

	// Get user preferences if user is authenticated
	var userPrefs *UserViewPreference
	if userID > 0 {
		userPrefs, _ = getUserViewPreferences(ctx, pool, userID, viewID)
	}

	// Apply visibility
	applyVisibility(fields, userPrefs)

	return &ViewDefinition{
		ViewID:      viewID,
		Model:       model,
		Type:        viewType,
		Name:        viewName,
		Fields:      fields,
		HasOptional: hasOptional,
	}, nil
}
