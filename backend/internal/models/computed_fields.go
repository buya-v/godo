package models

import (
	"context"
	"fmt"
	"strings"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/computed"
	"github.com/odoo-core/platform/internal/orm/registry"
)

// RegisterComputedFields registers compute methods for computed fields
func RegisterComputedFields(dbPool *db.Pool, reg *registry.Registry) error {
	// Register dependencies for all computed fields in all models
	graph := computed.GetGraph()
	for _, modelName := range reg.List() {
		model, err := reg.Get(modelName)
		if err != nil {
			continue
		}
		
		// Register dependencies for computed fields
		for fieldName, field := range model.Fields {
			if field.Compute != "" && len(field.Depends) > 0 {
				// Register dependencies in the graph
				// Use model.field format for unique identification
				fullFieldName := fmt.Sprintf("%s.%s", model.Name, fieldName)
				graph.AddDependency(fullFieldName, field.Depends)
			}
		}
	}
	
	// Register display_name for res.partner
	partnerModel, err := reg.Get("res.partner")
	if err != nil {
		return fmt.Errorf("res.partner model not found: %w", err)
	}
	
	// Check if display_name field exists (it should have Compute set from loader)
	field, ok := partnerModel.Fields["display_name"]
	if !ok {
		// Field doesn't exist - skip registration (might not be defined yet)
		return nil
	}
	
	// Register compute method
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		// Build display name from name field
		name, _ := record["name"].(string)
		if name == "" {
			return "[No Name]", nil
		}
		return name, nil
	}
	
	// Register the compute method - this will also update the field metadata
	// Use the depends from the field definition if available, otherwise use ["name"]
	depends := field.Depends
	if len(depends) == 0 {
		depends = []string{"name"}
	}
	
	err = computed.RegisterComputedField(partnerModel, "display_name", "_compute_display_name", depends, computeFunc)
	if err != nil {
		return fmt.Errorf("failed to register display_name compute: %w", err)
	}

	// Register full_name computed field if it exists
	if field, ok := partnerModel.Fields["full_name"]; ok && field.Compute != "" {
		computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			// Build full name from name and email
			name, _ := record["name"].(string)
			email, _ := record["email"].(string)
			
			var parts []string
			if name != "" {
				parts = append(parts, name)
			}
			if email != "" {
				parts = append(parts, fmt.Sprintf("<%s>", email))
			}
			
			if len(parts) == 0 {
				return "[No Name]", nil
			}
			return strings.Join(parts, " "), nil
		}
		err := computed.RegisterComputedField(partnerModel, "full_name", "_compute_full_name", []string{"name", "email"}, computeFunc)
		if err != nil {
			return fmt.Errorf("failed to register full_name compute: %w", err)
		}
	}

	return nil
}

