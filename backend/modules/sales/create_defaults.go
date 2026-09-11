package sales

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	// sale.order.line.name is NOT NULL in the reference (and in godo's own
	// schema). The reference derives it from the product on create when the
	// client omits it; without this hook godo rejects the create with
	// SQLSTATE 23502.
	operations.RegisterCreateDefaults("sale.order.line", defaultSaleOrderLineName)
}

// defaultSaleOrderLineName reproduces the reference's _compute_name for
// sale.order.line: when name is missing or empty and a product is set, the
// line inherits the product's display name. The reference also appends
// description_sale; godo's product model has no such field, so only the
// display-name half is replicated here (recorded as a gap on APP-SALE-001).
func defaultSaleOrderLineName(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, values map[string]interface{}) error {
	if name, ok := values["name"].(string); ok && strings.TrimSpace(name) != "" {
		return nil
	}
	productID, ok := saleLineRefID(values["product_id"])
	if !ok {
		return nil
	}

	var name, defaultCode string
	err := dbPool.QueryRow(ctx,
		`SELECT name, COALESCE(default_code, '') FROM product_product WHERE id = $1`,
		productID).Scan(&name, &defaultCode)
	if err != nil {
		// Leave name unset: a missing product or table must not be masked
		// here. The INSERT (or the foreign key) reports the real problem.
		return nil
	}
	values["name"] = productDisplayName(name, defaultCode)
	return nil
}

// productDisplayName mirrors the product.product display_name compute in
// internal/models: "[default_code] name", or "[No Name]" when both are empty.
func productDisplayName(name, defaultCode string) string {
	var parts []string
	if defaultCode != "" {
		parts = append(parts, fmt.Sprintf("[%s]", defaultCode))
	}
	if name != "" {
		parts = append(parts, name)
	}
	if len(parts) == 0 {
		return "[No Name]"
	}
	return strings.Join(parts, " ")
}

// saleLineRefID accepts the shapes a many2one value can arrive in: a bare
// number, a JSON number, or a recordset pair such as [id, "display name"].
func saleLineRefID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), v == float64(int64(v))
	case json.Number:
		parsed, err := v.Int64()
		return parsed, err == nil
	case []interface{}:
		if len(v) == 0 {
			return 0, false
		}
		return saleLineRefID(v[0])
	case []int64:
		if len(v) == 0 {
			return 0, false
		}
		return v[0], true
	default:
		return 0, false
	}
}
