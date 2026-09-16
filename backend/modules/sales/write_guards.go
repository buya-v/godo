package sales

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	operations.RegisterWriteGuard("sale.order.line", guardSaleOrderLineWrite)
}

// saleOrderLineProtectedFields is the godo-name subset of the reference's
// sale.order.line._get_protected_fields(). The reference also protects
// product_uom and analytic_distribution, which godo does not model, and it
// names the taxes field tax_id where godo registers tax_ids, so that is the
// name a client writes here.
var saleOrderLineProtectedFields = []string{
	"product_id", "name", "price_unit", "product_uom_qty", "tax_ids",
}

// guardSaleOrderLineWrite reproduces the locked-order branch of
// sale.order.line.write: when any target line's order is locked and the values
// change a protected field, the reference raises UserError naming the modified
// fields' labels. Fields it does not protect (discount, sequence, ...) and
// writes on the order itself stay allowed, as they do in the reference.
func guardSaleOrderLineWrite(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, ids []int64, values map[string]interface{}) error {
	modified := make([]string, 0, len(saleOrderLineProtectedFields))
	for _, field := range saleOrderLineProtectedFields {
		if _, ok := values[field]; ok {
			modified = append(modified, field)
		}
	}
	if len(modified) == 0 || reg == nil {
		return nil
	}

	lineModel, ok := reg.Get("sale.order.line")
	if !ok {
		return nil
	}
	if _, ok := lineModel.Fields()["order_id"]; !ok {
		return nil
	}
	orderModel, ok := reg.Get("sale.order")
	if !ok {
		return nil
	}
	if _, ok := orderModel.Fields()["locked"]; !ok {
		return nil
	}

	var locked bool
	if err := dbPool.QueryRow(ctx,
		fmt.Sprintf(`SELECT COALESCE(bool_or(COALESCE(o.locked, false)), false)
		              FROM %s l JOIN %s o ON o.id = l.order_id
		             WHERE l.id = ANY($1)`, lineModel.Table(), orderModel.Table()), ids).Scan(&locked); err != nil {
		return fmt.Errorf("check sale.order.line order lock before write: %w", err)
	}
	if !locked {
		return nil
	}

	labels := make([]string, 0, len(modified))
	for _, field := range modified {
		if def, ok := lineModel.Fields()[field]; ok {
			labels = append(labels, def.Description())
		}
	}
	if len(labels) == 0 {
		return nil
	}
	return &operations.ClassifiedError{
		Class:   operations.OdooUserError,
		Message: "It is forbidden to modify the following fields in a locked order:\n" + strings.Join(labels, "\n"),
	}
}
