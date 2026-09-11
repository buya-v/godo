package product

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// Register post-install hook to set up computed fields
	modules.RegisterPostInstallHook("product", func(ctx context.Context) error {
		return registerProductComputedFields()
	})

	// Register pre-uninstall hook to clean up
	modules.RegisterPreUninstallHook("product", func(ctx context.Context) error {
		// Computed fields will be automatically cleaned up when models are unregistered
		return nil
	})
}

func registerProductComputedFields() error {
	reg := registry.GetRegistry()

	// Register computed fields for product.product
	productModel, ok := reg.Get("product.product")
	if ok {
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
					// product.product._compute_display_name returns the empty
					// name when there is no default_code and no name.
					return "", nil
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

// Helper function to convert interface{} to float64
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
	case int32:
		return float64(val), true
	default:
		return 0, false
	}
}
