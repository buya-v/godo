package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productUomCategFields := map[string]*registry.Field{
		"id":         registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":       registry.NewField("name", "char", "UoM Category Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"created_at": registry.NewField("created_at", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"updated_at": registry.NewField("updated_at", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("product.uom.categ", "product_uom_categ", "UoM Categories", "", productUomCategFields),
	); err != nil {
		panic(err)
	}
}

