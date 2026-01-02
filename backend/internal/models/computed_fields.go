package models

import (
	"context"
	"fmt"
	"strings"

	"godo/internal/db"
	"godo/internal/orm/computed"
	"godo/internal/orm/registry"
)

// RegisterComputedFields registers compute methods for computed fields
func RegisterComputedFields(dbPool *db.Pool, reg *registry.Registry) error {
	// Register dependencies for all computed fields in all models
	graph := computed.GetGraph()
	for _, modelName := range reg.List() {
		model, ok := reg.Get(modelName)
		if !ok {
			continue
		}

		for fieldName, field := range model.Fields() {
			if field.Compute() != "" && len(field.Depends()) > 0 {
				fullFieldName := fmt.Sprintf("%s.%s", model.Name(), fieldName)
				graph.AddDependency(fullFieldName, field.Depends())
			}
		}
	}

	// Register display_name for res.partner
	partnerModel, ok := reg.Get("res.partner")
	if !ok {
		return fmt.Errorf("res.partner model not found")
	}

	// Check if display_name field exists (it should have Compute set from loader)
	field, ok := partnerModel.Fields()["display_name"]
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
	depends := field.Depends()
	if len(depends) == 0 {
		depends = []string{"name"}
	}

	err := computed.RegisterComputedField(partnerModel, "display_name", "_compute_display_name", depends, computeFunc)
	if err != nil {
		return fmt.Errorf("failed to register display_name compute: %w", err)
	}

	// Register full_name computed field if it exists
	if field, ok := partnerModel.Fields()["full_name"]; ok && field.Compute() != "" {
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

	// Register computed fields for product.product
	// Note: Product module now handles its own computed fields via post-install hook
	// This code is kept for backward compatibility but will be skipped if product module is installed
	productModel, ok := reg.Get("product.product")
	if ok {
		// Check if product module is installed - if so, skip (handled by module hook)
		// For now, we'll still register to support both scenarios
		// Register display_name
		if field, ok := productModel.Fields()["display_name"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				name, _ := record["name"].(string)
				defaultCode, _ := record["default_code"].(string)
				
				var parts []string
				if defaultCode != "" {
					parts = append(parts, fmt.Sprintf("[%s]", defaultCode))
				}
				if name != "" {
					parts = append(parts, name)
				}
				
				if len(parts) == 0 {
					return "[No Name]", nil
				}
				return strings.Join(parts, " "), nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"name", "default_code"}
			}
			err := computed.RegisterComputedField(productModel, "display_name", "_compute_display_name", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register product display_name compute: %w", err)
			}
		}

		// Register margin
		if field, ok := productModel.Fields()["margin"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				listPrice, _ := getFloat64(record["list_price"])
				standardPrice, _ := getFloat64(record["standard_price"])
				margin := listPrice - standardPrice
				return margin, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"list_price", "standard_price"}
			}
			err := computed.RegisterComputedField(productModel, "margin", "_compute_margin", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register margin compute: %w", err)
			}
		}

		// Register margin_percent
		if field, ok := productModel.Fields()["margin_percent"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				listPrice, _ := getFloat64(record["list_price"])
				standardPrice, _ := getFloat64(record["standard_price"])
				
				if listPrice == 0 {
					return 0.0, nil
				}
				marginPercent := ((listPrice - standardPrice) / listPrice) * 100.0
				return marginPercent, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"list_price", "standard_price"}
			}
			err := computed.RegisterComputedField(productModel, "margin_percent", "_compute_margin_percent", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register margin_percent compute: %w", err)
			}
		}
	}

	// Register computed fields for product.category
	categoryModel, ok := reg.Get("product.category")
	if ok {
		// Register complete_name
		if field, ok := categoryModel.Fields()["complete_name"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				name, _ := record["name"].(string)
				// For now, just return name. In a full implementation, we'd traverse parent_id
				// to build the full path like "Parent / Child / Grandchild"
				return name, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"name", "parent_id"}
			}
			err := computed.RegisterComputedField(categoryModel, "complete_name", "_compute_complete_name", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register category complete_name compute: %w", err)
			}
		}
	}

	return nil
}

// getFloat64 safely converts interface{} to float64
func getFloat64(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	default:
		return 0.0, false
	}
}
