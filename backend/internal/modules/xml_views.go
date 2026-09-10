package modules

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// ViewLoader handles loading XML view definitions
type ViewLoader struct {
	dbPool         db.Querier
	viewCache      *ViewCache
	enhancedParser *EnhancedViewParser
}

// NewViewLoader creates a new view loader
func NewViewLoader(dbPool db.Querier) *ViewLoader {
	return &ViewLoader{
		dbPool:         dbPool,
		viewCache:      NewViewCache(dbPool, 5*time.Minute),
		enhancedParser: NewEnhancedViewParser(dbPool),
	}
}

// LoadViews loads all XML view files from a module's views directory
func (vl *ViewLoader) LoadViews(ctx context.Context, module *Module) error {
	viewsPath := filepath.Join(module.Path, "views")

	// Check if views directory exists
	if _, err := os.Stat(viewsPath); os.IsNotExist(err) {
		// No views directory - that's fine
		return nil
	}

	// Find all XML files in views directory
	var xmlFiles []string
	err := filepath.Walk(viewsPath, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && strings.HasSuffix(strings.ToLower(info.Name()), ".xml") {
			xmlFiles = append(xmlFiles, path)
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to walk views directory: %w", err)
	}

	// Parse and load each XML file
	for _, xmlFile := range xmlFiles {
		if err := vl.loadViewFile(ctx, xmlFile, module.Name); err != nil {
			return fmt.Errorf("failed to load view file %s: %w", xmlFile, err)
		}
	}

	return nil
}

// loadViewFile loads a single XML view file
func (vl *ViewLoader) loadViewFile(ctx context.Context, xmlPath string, moduleName string) error {
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		return fmt.Errorf("failed to read XML file: %w", err)
	}

	// Try enhanced parsing first
	enhancedData, err := vl.enhancedParser.ParseEnhancedView(ctx, data)
	if err == nil && len(enhancedData.Records) > 0 {
		// Use enhanced parser results
		for _, record := range enhancedData.Records {
			if err := vl.insertEnhancedView(ctx, record, moduleName); err != nil {
				return fmt.Errorf("failed to insert enhanced view: %w", err)
			}
		}
		return nil
	}

	// Fallback to basic parsing
	var viewData ViewData
	if err := xml.Unmarshal(data, &viewData); err != nil {
		return fmt.Errorf("failed to parse XML: %w", err)
	}

	// Insert views into database
	for _, record := range viewData.Records {
		if err := vl.insertView(ctx, record, moduleName); err != nil {
			return fmt.Errorf("failed to insert view: %w", err)
		}
	}

	return nil
}

// ViewData represents the root element of a view XML file
type ViewData struct {
	XMLName xml.Name     `xml:"odoo"`
	Records []ViewRecord `xml:"record"`
}

// ViewRecord represents a single view record
type ViewRecord struct {
	ID    string  `xml:"id,attr"`
	Model string  `xml:"model,attr"`
	View  ViewDef `xml:"field"`
}

// ViewDef represents a view definition
type ViewDef struct {
	Name     string `xml:"name,attr"`
	Type     string `xml:"type,attr"`
	Arch     string `xml:",chardata"`
	Priority int    `xml:"priority,attr"`
	Inherit  string `xml:"inherit_id,attr"`
}

// insertView inserts a view into the ir_ui_view table
func (vl *ViewLoader) insertView(ctx context.Context, record ViewRecord, moduleName string) error {

	// Check if view already exists (by external ID in ir_model_data)
	var existingID int
	err := vl.dbPool.QueryRow(ctx, `
		SELECT irv.id
		FROM ir_ui_view irv
		JOIN ir_model_data imd ON imd.res_id = irv.id
		WHERE imd.module = $1 AND imd.name = $2
	`, moduleName, record.ID).Scan(&existingID)

	if err == nil {
		// View exists, update it
		_, err = vl.dbPool.Exec(ctx, `
			UPDATE ir_ui_view
			SET name = $1, model = $2, type = $3, arch = $4, priority = COALESCE($5, 16), write_date = CURRENT_TIMESTAMP
			WHERE id = $6
		`, record.View.Name, record.Model, record.View.Type, record.View.Arch, record.View.Priority, existingID)
		if err == nil {
			// Invalidate cache for this view
			vl.viewCache.InvalidateByID(existingID)
			vl.viewCache.InvalidateByModel(record.Model)
		}
		return err
	}

	// Resolve inherit_id reference if present
	var inheritID *int
	if record.View.Inherit != "" {
		// Try to resolve external ID reference (format: module.view_id)
		parts := strings.SplitN(record.View.Inherit, ".", 2)
		if len(parts) == 2 {
			var resolvedID int
			err := vl.dbPool.QueryRow(ctx, `
				SELECT irv.id
				FROM ir_ui_view irv
				JOIN ir_model_data imd ON imd.res_id = irv.id
				WHERE imd.module = $1 AND imd.name = $2 AND imd.model = 'ir.ui.view'
			`, parts[0], parts[1]).Scan(&resolvedID)
			if err == nil {
				inheritID = &resolvedID
			}
			// If resolution fails, we'll store the inherit_id as-is and resolve later
		}
	}

	// View doesn't exist, insert it
	var viewID int
	err = vl.dbPool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, priority, inherit_id, active, create_date, write_date)
		VALUES ($1, $2, $3, $4, COALESCE($5, 16), $6, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING id
	`, record.View.Name, record.Model, record.View.Type, record.View.Arch, record.View.Priority, inheritID).Scan(&viewID)

	if err != nil {
		return fmt.Errorf("failed to insert view: %w", err)
	}

	// Create external ID record
	_, err = vl.dbPool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ($1, $2, 'ir.ui.view', $3)
		ON CONFLICT (module, name) DO UPDATE SET res_id = $3
	`, moduleName, record.ID, viewID)

	if err == nil {
		// Invalidate cache for this view
		vl.viewCache.InvalidateByID(viewID)
		vl.viewCache.InvalidateByModel(record.Model)
	}

	return err
}

// insertEnhancedView inserts an enhanced view into the database
func (vl *ViewLoader) insertEnhancedView(ctx context.Context, record EnhancedViewRecord, moduleName string) error {
	// Get arch content
	archContent := vl.enhancedParser.GetProcessedArch(&record.View)

	// Get domain and context
	domain, _ := vl.enhancedParser.GetDomain(&record.View)
	contextMap := vl.enhancedParser.GetContext(&record.View)

	// Convert domain to JSON string for storage
	domainStr := ""
	if len(domain) > 0 {
		if b, err := json.Marshal(domain); err == nil {
			domainStr = string(b)
		} else {
			domainStr = fmt.Sprintf("%v", domain)
		}
	} else if record.View.Domain != "" {
		domainStr = record.View.Domain
	}

	// Convert context to JSON string for storage
	contextStr := ""
	if len(contextMap) > 0 {
		if b, err := json.Marshal(contextMap); err == nil {
			contextStr = string(b)
		} else {
			contextStr = fmt.Sprintf("%v", contextMap)
		}
	} else if record.View.Context != "" {
		contextStr = record.View.Context
	}

	targetModel := record.Model
	if (targetModel == "" || targetModel == "ir.ui.view") && record.View.Model != "" {
		targetModel = record.View.Model
	}

	// Resolve inherit_id reference if present
	var inheritID *int
	inheritRef := record.View.Inherit
	if inheritRef != "" {
		parts := strings.SplitN(inheritRef, ".", 2)
		if len(parts) == 2 {
			var resolvedID int
			err := vl.dbPool.QueryRow(ctx, `
				SELECT irv.id
				FROM ir_ui_view irv
				JOIN ir_model_data imd ON imd.res_id = irv.id
				WHERE imd.module = $1 AND imd.name = $2 AND imd.model = 'ir.ui.view'
			`, parts[0], parts[1]).Scan(&resolvedID)
			if err == nil {
				inheritID = &resolvedID
			}
		}
	}

	// Check if view already exists
	var existingID int
	err := vl.dbPool.QueryRow(ctx, `
		SELECT irv.id
		FROM ir_ui_view irv
		JOIN ir_model_data imd ON imd.res_id = irv.id
		WHERE imd.module = $1 AND imd.name = $2
	`, moduleName, record.ID).Scan(&existingID)

	if err == nil {
		// View exists, update it
		_, err = vl.dbPool.Exec(ctx, `
			UPDATE ir_ui_view
			SET name = $1, model = $2, type = $3, arch = $4, priority = COALESCE($5, 16), inherit_id = COALESCE($6, inherit_id), write_date = CURRENT_TIMESTAMP
			WHERE id = $7
		`, record.View.Name, targetModel, record.View.Type, archContent, record.View.Priority, inheritID, existingID)

		// Update domain and context if columns exist
		if domainStr != "" || contextStr != "" {
			_, _ = vl.dbPool.Exec(ctx, `
				UPDATE ir_ui_view
				SET domain = COALESCE(NULLIF($1, ''), domain), context = COALESCE(NULLIF($2, ''), context)
				WHERE id = $3
			`, domainStr, contextStr, existingID)
		}
		if err == nil {
			vl.viewCache.InvalidateByID(existingID)
			vl.viewCache.InvalidateByModel(targetModel)
		}
		return err
	}

	// View doesn't exist, insert it
	var viewID int
	err = vl.dbPool.QueryRow(ctx, `
		INSERT INTO ir_ui_view (name, model, type, arch, priority, inherit_id, active, create_date, write_date)
		VALUES ($1, $2, $3, $4, COALESCE($5, 16), $6, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		RETURNING id
	`, record.View.Name, targetModel, record.View.Type, archContent, record.View.Priority, inheritID).Scan(&viewID)

	if err != nil {
		return fmt.Errorf("failed to insert view: %w", err)
	}

	// Update domain and context if present
	if domainStr != "" || contextStr != "" {
		_, _ = vl.dbPool.Exec(ctx, `
			UPDATE ir_ui_view
			SET domain = NULLIF($1, ''), context = NULLIF($2, '')
			WHERE id = $3
		`, domainStr, contextStr, viewID)
	}

	// Create external ID record
	_, err = vl.dbPool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ($1, $2, 'ir.ui.view', $3)
		ON CONFLICT (module, name) DO UPDATE SET res_id = $3
	`, moduleName, record.ID, viewID)

	if err == nil {
		vl.viewCache.InvalidateByID(viewID)
		vl.viewCache.InvalidateByModel(targetModel)
	}

	return err
}

// ParseViewXML parses a simple XML view structure
func ParseViewXML(xmlData []byte) (*ViewData, error) {
	var viewData ViewData
	if err := xml.Unmarshal(xmlData, &viewData); err != nil {
		return nil, err
	}
	return &viewData, nil
}
