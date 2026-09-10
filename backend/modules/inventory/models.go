package inventory

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// Stock Location model
	locationFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Location Name", true, false, true, "", "", "", "", []string{}),
		"complete_name": registry.NewField("complete_name", "char", "Full Location Name", false, true, true, "", "", "", "", []string{}),
		"parent_id":  registry.NewField("parent_id", "many2one", "Parent Location", false, false, true, "stock.location", "", "", "", []string{}),
		"usage":      registry.NewField("usage", "selection", "Location Type", false, false, true, "", "", "", "", []string{}),
		"active":     registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	locationModel := registry.NewModel("stock.location", "stock_location", "Stock Location", "inventory", locationFields)
	reg.Register(locationModel)

	// Stock Warehouse model
	warehouseFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Warehouse Name", true, false, true, "", "", "", "", []string{}),
		"code":       registry.NewField("code", "char", "Short Name", true, false, true, "", "", "", "", []string{}),
		"company_id": registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"partner_id": registry.NewField("partner_id", "many2one", "Address", false, false, true, "res.partner", "", "", "", []string{}),
		"active":     registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
	}
	warehouseModel := registry.NewModel("stock.warehouse", "stock_warehouse", "Stock Warehouse", "inventory", warehouseFields)
	reg.Register(warehouseModel)

	// Stock Move model
	moveFields := map[string]*registry.Field{
		"name":             registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", []string{}),
		"product_id":       registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"product_uom_qty":  registry.NewField("product_uom_qty", "float", "Demand", false, false, true, "", "", "", "", []string{}),
		"quantity":         registry.NewField("quantity", "float", "Quantity Done", false, false, true, "", "", "", "", []string{}),
		"location_id":      registry.NewField("location_id", "many2one", "Source Location", true, false, true, "stock.location", "", "", "", []string{}),
		"location_dest_id": registry.NewField("location_dest_id", "many2one", "Destination Location", true, false, true, "stock.location", "", "", "", []string{}),
		"date":             registry.NewField("date", "datetime", "Date", false, false, true, "", "", "", "", []string{}),
		"state":            registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}),
		"company_id":       registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
		"reference":        registry.NewField("reference", "char", "Reference", false, false, true, "", "", "", "", []string{}),
	}
	moveModel := registry.NewModel("stock.move", "stock_move", "Stock Move", "inventory", moveFields)
	reg.Register(moveModel)

	// Stock Quant model (on-hand inventory)
	quantFields := map[string]*registry.Field{
		"product_id":   registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"location_id":  registry.NewField("location_id", "many2one", "Location", true, false, true, "stock.location", "", "", "", []string{}),
		"quantity":     registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"reserved_quantity": registry.NewField("reserved_quantity", "float", "Reserved Quantity", false, false, true, "", "", "", "", []string{}),
		"company_id":   registry.NewField("company_id", "many2one", "Company", false, false, true, "res.company", "", "", "", []string{}),
	}
	quantModel := registry.NewModel("stock.quant", "stock_quant", "Stock Quant", "inventory", quantFields)
	reg.Register(quantModel)
}
