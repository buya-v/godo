package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productUomFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Unit of Measure", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"category_id": registry.NewField("category_id", "many2one", "UoM Category", false, false, false, "product.uom.categ", "", "", "", nil),
		"factor":      registry.NewField("factor", "float", "Ratio", false, false, false, "", "", "", "", nil),
		"uom_type":    registry.NewField("uom_type", "selection", "Type", false, false, false, "", "", "", "", nil),
		"rounding":    registry.NewField("rounding", "float", "Rounding Precision", false, false, false, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("product.uom", "product_uom", "Unit of Measure", "", productUomFields),
	); err != nil {
		panic(err)
	}
}
