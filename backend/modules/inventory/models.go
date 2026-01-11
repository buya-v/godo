package inventory

import (
	"godo/internal/orm/registry"
)

// RegisterModels registers Inventory models
func RegisterModels(reg *registry.Registry) {
	// Stock Location model
	locationFields := map[string]*registry.Field{
		"name":      registry.NewField("name", "char", "Location Name", true, false, true, "", "", "", "", []string{}),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent Location", false, false, true, "stock.location", "", "", "", []string{}),
		"usage":     registry.NewField("usage", "selection", "Location Type", false, false, true, "", "", "", "", []string{}), // internal, customer, supplier, inventory
	}
	locationModel := registry.NewModel("stock.location", "stock_location", "Stock Location", "base", locationFields)
	reg.Register(locationModel)

	// Stock Move model
	moveFields := map[string]*registry.Field{
		"name":             registry.NewField("name", "char", "Description", true, false, true, "", "", "", "", []string{}),
		"product_id":       registry.NewField("product_id", "many2one", "Product", true, false, true, "product.product", "", "", "", []string{}),
		"quantity":         registry.NewField("quantity", "float", "Quantity", false, false, true, "", "", "", "", []string{}),
		"location_id":      registry.NewField("location_id", "many2one", "Source Location", false, false, true, "stock.location", "", "", "", []string{}),
		"location_dest_id": registry.NewField("location_dest_id", "many2one", "Destination Location", false, false, true, "stock.location", "", "", "", []string{}),
		"date":             registry.NewField("date", "datetime", "Date", false, false, true, "", "", "", "", []string{}),
		"state":            registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}), // draft, confirmed, done
	}
	moveModel := registry.NewModel("stock.move", "stock_move", "Stock Move", "base", moveFields)
	reg.Register(moveModel)
}
