package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productUomFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Unit of Measure", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"category_id": registry.NewField("category_id", "many2one", "UoM Category", false, false, true, "product.uom.categ", "", "", "", nil),
		"factor":      registry.NewField("factor", "float", "Ratio", false, false, true, "", "", "", "", nil),
		"uom_type": registry.NewField("uom_type", "selection", "Type", false, false, true, "", "", "", "", nil).
			SetSelection("bigger", "Bigger than the reference Unit of Measure", "reference", "Reference Unit of Measure for this category", "smaller", "Smaller than the reference Unit of Measure"),
		"rounding":    registry.NewField("rounding", "float", "Rounding Precision", false, false, true, "", "", "", "", nil),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("product.uom", "product_uom", "Unit of Measure", "", productUomFields),
	); err != nil {
		panic(err)
	}
}
