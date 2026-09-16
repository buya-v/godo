package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productCategoryFields := map[string]*registry.Field{
		"id":        registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":      registry.NewField("name", "char", "Category Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"parent_id": registry.NewField("parent_id", "many2one", "Parent Category", false, false, true, "product.category", "", "", "", nil),
		// The reference names this child_id -- singular, despite being a
		// one2many. Its relation used to be the string "product.category,parent_id",
		// packing the inverse into the relation because there was nowhere else to
		// put it; no model resolves under that name, so the field silently read
		// as absent. The inverse is now declared properly.
		"child_id":      registry.NewField("child_id", "one2many", "Child Categories", false, false, false, "product.category", "", "", "", nil).SetRelationField("parent_id"),
		"complete_name": registry.NewField("complete_name", "char", "Complete Name", false, true, false, "", "", "", "_compute_complete_name", []string{"name", "parent_id"}),
		"active":        registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"description":   registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", nil).SetTranslate(true),
		"create_date":   registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("product.category", "product_category", "Product Categories", "", productCategoryFields),
	); err != nil {
		panic(err)
	}
}
