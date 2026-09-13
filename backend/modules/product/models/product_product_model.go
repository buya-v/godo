package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productProductFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Product Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"description":      registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil).SetTranslate(true),
		"description_sale": registry.NewField("description_sale", "text", "Sales Description", false, false, false, "", "", "", "", nil).SetTranslate(true),
		"list_price":       registry.NewField("list_price", "float", "Sales Price", false, false, false, "", "", "", "", nil),
		"standard_price":   registry.NewField("standard_price", "float", "Cost", false, false, false, "", "", "", "", nil),
		"categ_id":         registry.NewField("categ_id", "many2one", "Product Category", false, false, false, "product.category", "", "", "", nil),
		"type":             registry.NewField("type", "selection", "Product Type", false, false, false, "", "", "", "", nil),
		"is_storable":      registry.NewField("is_storable", "boolean", "Track Inventory", false, false, false, "", "", "A storable product is a product for which you manage stock.", "", nil),
		"sale_ok":          registry.NewField("sale_ok", "boolean", "Can be Sold", false, false, false, "", "", "", "", nil),
		"purchase_ok":      registry.NewField("purchase_ok", "boolean", "Can be Purchased", false, false, false, "", "", "", "", nil),
		"active":           registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"barcode":          registry.NewField("barcode", "char", "Barcode", false, false, false, "", "", "", "", nil),
		"default_code":     registry.NewField("default_code", "char", "Internal Reference", false, false, false, "", "", "", "", nil),
		"uom_id":           registry.NewField("uom_id", "many2one", "Unit of Measure", false, false, false, "product.uom", "", "", "", nil),
		"display_name":     registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name", "default_code"}),
		"margin":           registry.NewField("margin", "float", "Margin", false, true, false, "", "", "", "_compute_margin", []string{"list_price", "standard_price"}),
		"margin_percent":   registry.NewField("margin_percent", "float", "Margin (%)", false, true, false, "", "", "", "_compute_margin_percent", []string{"list_price", "standard_price"}),
		"create_date":      registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	productProduct := registry.NewModel("product.product", "product_product", "Products", "", productProductFields)
	// The reference composes display_name as "[default_code] name" and searches
	// it through the stored name/default_code columns. Map a display_name search
	// onto those columns so it stays SQL-side instead of scanning the table.
	productProduct.SetNameSearchFields("name", "default_code")
	if err := registry.GetRegistry().Register(productProduct); err != nil {
		panic(err)
	}
}
