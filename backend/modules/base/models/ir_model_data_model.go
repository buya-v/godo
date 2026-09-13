package models

import "github.com/buya-v/godo/internal/orm/registry"

// ir.model.data maps a module-qualified external ID (xmlid) onto the record it
// names. The table already existed and drives the module loader and view
// inheritance, but it was not exposed to the ORM, so a client could not resolve
// an xmlid such as sale.action_orders to the action row it points at. Odoo
// exposes the same model, and resolving window actions by xmlid is how the
// compatibility differential compares godo's actions with the reference.
func init() {
	irModelDataFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"module":      registry.NewField("module", "char", "Module", true, false, false, "", "", "", "", nil),
		"name":        registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"model":       registry.NewField("model", "char", "Model", true, false, false, "", "", "", "", nil),
		"res_id":      registry.NewField("res_id", "integer", "Record ID", true, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.model.data", "ir_model_data", "External ID", "", irModelDataFields),
	); err != nil {
		panic(err)
	}
}
