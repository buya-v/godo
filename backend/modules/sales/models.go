package sales

import (
	"godo/internal/orm/registry"
)

// RegisterModels registers Sales models
func RegisterModels(reg *registry.Registry) {
	// Sale Order model
	orderFields := map[string]*registry.Field{
		"name":         registry.NewField("name", "char", "Order Reference", true, false, true, "", "", "", "", []string{}),
		"partner_id":   registry.NewField("partner_id", "many2one", "Customer", true, false, true, "res.partner", "", "", "", []string{}),
		"date_order":   registry.NewField("date_order", "datetime", "Order Date", false, false, true, "", "", "", "", []string{}),
		"state":        registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}), // draft, sent, sale, done, cancel
		"amount_total": registry.NewField("amount_total", "float", "Total", false, false, true, "", "", "", "", []string{}),
		"user_id":      registry.NewField("user_id", "many2one", "Salesperson", false, false, true, "res.users", "", "", "", []string{}),
		"note":         registry.NewField("note", "text", "Terms and Conditions", false, false, true, "", "", "", "", []string{}),
	}
	orderModel := registry.NewModel("sale.order", "sale_order", "Sales Order", "base", orderFields)
	reg.Register(orderModel)

	// Sale Order Line model
	lineFields := map[string]*registry.Field{
		"order_id":    registry.NewField("order_id", "many2one", "Order", true, false, true, "sale.order", "", "", "", []string{}),
		"product_id":  registry.NewField("product_id", "many2one", "Product", false, false, true, "product.product", "", "", "", []string{}),
		"name":        registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", []string{}),
		"quantity":    registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"price_unit":  registry.NewField("price_unit", "float", "Unit Price", false, false, true, "", "", "", "", []string{}),
		"price_total": registry.NewField("price_total", "float", "Total", false, false, true, "", "", "", "", []string{}),
	}
	lineModel := registry.NewModel("sale.order.line", "sale_order_line", "Sales Order Line", "base", lineFields)
	reg.Register(lineModel)
}
