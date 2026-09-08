package rest

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/gin-gonic/gin"
)

// ViewField represents a field in a view definition
type ViewField struct {
	Name     string  `json:"name"`
	Label    string  `json:"label,omitempty"`
	Type     string  `json:"type,omitempty"`
	Widget   string  `json:"widget,omitempty"`
	Relation string  `json:"relation,omitempty"` // target model for many2one/many2many/one2many fields
	Optional *string `json:"optional,omitempty"` // nil = always show, "show" = optional default visible, "hide" = optional default hidden
	Visible  bool    `json:"visible"`            // computed based on optional + user preference
	Readonly bool    `json:"readonly,omitempty"`
	Required bool    `json:"required,omitempty"`
}

// FormGroup represents a group of fields in a form view
type FormGroup struct {
	Label  string      `json:"label,omitempty"`
	Fields []ViewField `json:"fields"`
	Cols   int         `json:"cols,omitempty"` // number of columns (default 2)
}

// FormPage represents a notebook tab/page in a form view
type FormPage struct {
	Label  string      `json:"label"`
	Groups []FormGroup `json:"groups,omitempty"`
	Fields []ViewField `json:"fields,omitempty"`
}

// FormNotebook represents a tabbed container in a form view
type FormNotebook struct {
	Pages []FormPage `json:"pages"`
}

// FormLayout represents the structured form layout
type FormLayout struct {
	Header   []ViewField   `json:"header,omitempty"`   // statusbar fields in header
	Sheet    []FormGroup   `json:"sheet,omitempty"`    // top-level groups
	Notebook *FormNotebook `json:"notebook,omitempty"` // tabs if present
}

// ViewDefinition represents a complete view definition with fields
type ViewDefinition struct {
	ViewID      int         `json:"view_id"`
	Model       string      `json:"model"`
	Type        string      `json:"type"`
	Name        string      `json:"name"`
	Fields      []ViewField `json:"fields"`
	Layout      *FormLayout `json:"layout,omitempty"` // structured layout for form views
	HasOptional bool        `json:"has_optional"`     // true if view has any optional fields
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

	// Parse structured layout for form views
	var layout *FormLayout
	if viewType == "form" {
		layout, _ = parseFormLayout(ctx, pool, model, arch)
	}

	return &ViewDefinition{
		ViewID:      viewID,
		Model:       model,
		Type:        viewType,
		Name:        viewName,
		Fields:      fields,
		Layout:      layout,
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

				// Get field metadata from ir_model_fields or registry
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
					field.Relation = fieldMeta.Relation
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

// parseFormLayout parses form view XML to extract structured layout with groups and notebooks
func parseFormLayout(ctx context.Context, pool *db.Pool, model, arch string) (*FormLayout, error) {
	// Always wrap in root element for consistent parsing
	archXML := "<root>" + strings.TrimSpace(arch) + "</root>"

	// Define XML structures for form view elements
	type xmlField struct {
		Name     string `xml:"name,attr"`
		Widget   string `xml:"widget,attr"`
		Optional string `xml:"optional,attr"`
		Readonly string `xml:"readonly,attr"`
		Required string `xml:"required,attr"`
		String   string `xml:"string,attr"`
	}

	type xmlGroup struct {
		XMLName xml.Name   `xml:"group"`
		String  string     `xml:"string,attr"`
		Cols    int        `xml:"cols,attr"`
		Fields  []xmlField `xml:"field"`
		Groups  []xmlGroup `xml:"group"`
	}

	type xmlPage struct {
		XMLName xml.Name   `xml:"page"`
		String  string     `xml:"string,attr"`
		Fields  []xmlField `xml:"field"`
		Groups  []xmlGroup `xml:"group"`
	}

	type xmlNotebook struct {
		XMLName xml.Name  `xml:"notebook"`
		Pages   []xmlPage `xml:"page"`
	}

	type xmlSheet struct {
		XMLName  xml.Name    `xml:"sheet"`
		Groups   []xmlGroup  `xml:"group"`
		Notebook xmlNotebook `xml:"notebook"`
		Fields   []xmlField  `xml:"field"`
	}

	type xmlHeader struct {
		XMLName xml.Name   `xml:"header"`
		Fields  []xmlField `xml:"field"`
	}

	type xmlForm struct {
		XMLName xml.Name  `xml:"form"`
		Header  xmlHeader `xml:"header"`
		Sheet   xmlSheet  `xml:"sheet"`
		Groups  []xmlGroup `xml:"group"`      // groups directly in form
		Fields  []xmlField `xml:"field"`      // fields directly in form
	}

	type xmlRoot struct {
		XMLName xml.Name `xml:"root"`
		Form    xmlForm  `xml:"form"`
	}

	var root xmlRoot
	if err := xml.Unmarshal([]byte(archXML), &root); err != nil {
		// If parsing fails, return nil layout (will use flat fields)
		return nil, nil
	}

	form := root.Form
	layout := &FormLayout{}
	fieldSet := make(map[string]bool) // Track unique fields across the form

	// Helper to convert xmlField to ViewField
	convertField := func(f xmlField) *ViewField {
		if f.Name == "" || fieldSet[f.Name] {
			return nil
		}
		fieldSet[f.Name] = true

		fieldMeta, _ := getFieldMetadata(ctx, pool, model, f.Name)

		field := ViewField{
			Name:     f.Name,
			Label:    f.String,
			Widget:   f.Widget,
			Readonly: f.Readonly == "1" || f.Readonly == "true",
			Required: f.Required == "1" || f.Required == "true",
			Visible:  true, // Default to visible in form layout
		}

		if f.Optional != "" {
			field.Optional = &f.Optional
		}

		if fieldMeta != nil {
			if field.Label == "" {
				field.Label = fieldMeta.Label
			}
			field.Type = fieldMeta.Type
			field.Relation = fieldMeta.Relation
			if !field.Required {
				field.Required = fieldMeta.Required
			}
		}

		if field.Label == "" {
			field.Label = formatFieldLabel(f.Name)
		}

		return &field
	}

	// Helper to collect all groups (flattening container groups that have no label)
	var collectGroups func(g xmlGroup) []FormGroup
	collectGroups = func(g xmlGroup) []FormGroup {
		var result []FormGroup

		// If this group has a label or direct fields, it's a "real" group
		if g.String != "" || len(g.Fields) > 0 {
			group := FormGroup{
				Label: g.String,
				Cols:  g.Cols,
			}
			if group.Cols == 0 {
				group.Cols = 2
			}

			// Add fields directly in this group
			for _, f := range g.Fields {
				if vf := convertField(f); vf != nil {
					group.Fields = append(group.Fields, *vf)
				}
			}

			result = append(result, group)
		}

		// Recursively collect nested groups
		for _, ng := range g.Groups {
			nestedGroups := collectGroups(ng)
			result = append(result, nestedGroups...)
		}

		return result
	}

	// Parse header fields
	for _, f := range form.Header.Fields {
		if vf := convertField(f); vf != nil {
			layout.Header = append(layout.Header, *vf)
		}
	}

	// Parse sheet groups - flatten nested container groups
	for _, g := range form.Sheet.Groups {
		groups := collectGroups(g)
		for _, group := range groups {
			if len(group.Fields) > 0 || group.Label != "" {
				layout.Sheet = append(layout.Sheet, group)
			}
		}
	}

	// Parse sheet-level fields (not in groups)
	if len(form.Sheet.Fields) > 0 {
		sheetFields := FormGroup{Label: ""}
		for _, f := range form.Sheet.Fields {
			if vf := convertField(f); vf != nil {
				sheetFields.Fields = append(sheetFields.Fields, *vf)
			}
		}
		if len(sheetFields.Fields) > 0 {
			layout.Sheet = append(layout.Sheet, sheetFields)
		}
	}

	// Parse notebook/pages
	if len(form.Sheet.Notebook.Pages) > 0 {
		layout.Notebook = &FormNotebook{}
		for _, p := range form.Sheet.Notebook.Pages {
			page := FormPage{
				Label: p.String,
			}

			// Add fields directly in page
			for _, f := range p.Fields {
				if vf := convertField(f); vf != nil {
					page.Fields = append(page.Fields, *vf)
				}
			}

			// Add groups in page
			for _, g := range p.Groups {
				groups := collectGroups(g)
				for _, group := range groups {
					if len(group.Fields) > 0 || group.Label != "" {
						page.Groups = append(page.Groups, group)
					}
				}
			}

			layout.Notebook.Pages = append(layout.Notebook.Pages, page)
		}
	}

	// Handle form-level groups (if no sheet wrapper)
	if len(layout.Sheet) == 0 && len(form.Groups) > 0 {
		for _, g := range form.Groups {
			groups := collectGroups(g)
			for _, group := range groups {
				if len(group.Fields) > 0 || group.Label != "" {
					layout.Sheet = append(layout.Sheet, group)
				}
			}
		}
	}

	// Handle form-level fields (if no sheet wrapper)
	if len(form.Fields) > 0 {
		formFields := FormGroup{Label: ""}
		for _, f := range form.Fields {
			if vf := convertField(f); vf != nil {
				formFields.Fields = append(formFields.Fields, *vf)
			}
		}
		if len(formFields.Fields) > 0 {
			layout.Sheet = append(layout.Sheet, formFields)
		}
	}

	// Return nil if layout is empty (no groups/notebook found)
	if len(layout.Header) == 0 && len(layout.Sheet) == 0 && layout.Notebook == nil {
		return nil, nil
	}

	return layout, nil
}

// FieldMetadata holds field metadata from ir_model_fields
type FieldMetadata struct {
	Name     string
	Label    string
	Type     string
	Required bool
	Relation string
}

// getFieldMetadata gets field metadata from ir_model_fields or registry
func getFieldMetadata(ctx context.Context, pool *db.Pool, model, fieldName string) (*FieldMetadata, error) {
	if pool == nil {
		return nil, nil // No database connection
	}

	var meta FieldMetadata

	// First try to get from ir_model_fields table (via join with ir_model)
	err := pool.QueryRow(ctx, `
		SELECT imf.name, COALESCE(imf.field_description, imf.name), imf.ttype, COALESCE(imf.required, false), COALESCE(imf.relation, '')
		FROM ir_model_fields imf
		JOIN ir_model im ON imf.model_id = im.id
		WHERE im.model = $1 AND imf.name = $2
	`, model, fieldName).Scan(&meta.Name, &meta.Label, &meta.Type, &meta.Required, &meta.Relation)

	if err == nil {
		return &meta, nil
	}

	// Fallback: Try to get field info from the registry
	reg := registry.GetRegistry()
	if reg != nil {
		if modelDef, ok := reg.Get(model); ok {
			fields := modelDef.Fields()
			if field, exists := fields[fieldName]; exists {
				return &FieldMetadata{
					Name:     field.Name(),
					Label:    field.Description(),
					Type:     field.Type(),
					Required: field.Required(),
					Relation: field.Relation(),
				}, nil
			}
		}
	}

	// Field not found in either database or registry - return nil without error
	// This is common for computed fields or fields not in the registry
	return nil, nil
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
