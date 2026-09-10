package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	productCategoryFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Category Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"parent_id":     registry.NewField("parent_id", "many2one", "Parent Category", false, false, false, "product.category", "", "", "", nil),
		"child_ids":     registry.NewField("child_ids", "one2many", "Child Categories", false, false, false, "product.category,parent_id", "", "", "", nil),
		"complete_name": registry.NewField("complete_name", "char", "Complete Name", false, true, false, "", "", "_compute_complete_name", "name,parent_id", []string{"name", "parent_id"}),
		"active":        registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"description":   registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil).SetTranslate(true),
		"create_date":   registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("product.category", "product_category", "Product Categories", "", productCategoryFields),
	); err != nil {
		panic(err)
	}
}
