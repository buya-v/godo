package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irSequenceFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"code":             registry.NewField("code", "char", "Sequence Code", true, false, false, "", "", "", "", nil),
		"implementation":   registry.NewField("implementation", "selection", "Implementation", false, false, false, "", "", "", "", nil).SetSelection("standard", "Standard", "no_gap", "No gap"),
		"prefix":           registry.NewField("prefix", "char", "Prefix", false, false, false, "", "", "", "", nil),
		"suffix":           registry.NewField("suffix", "char", "Suffix", false, false, false, "", "", "", "", nil),
		"padding":          registry.NewField("padding", "integer", "Padding", false, false, false, "", "", "", "", nil),
		"number_next":      registry.NewField("number_next", "integer", "Next Number", false, false, false, "", "", "", "", nil),
		"number_increment": registry.NewField("number_increment", "integer", "Increment", false, false, false, "", "", "", "", nil),
		"company_id":       registry.NewField("company_id", "many2one", "Company", false, false, false, "res.company", "", "", "", nil),
		"use_date_range":   registry.NewField("use_date_range", "boolean", "Use Date Range", false, false, false, "", "", "", "", nil),
		"active":           registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date":      registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.sequence", "ir_sequence", "Sequence", "", irSequenceFields),
	); err != nil {
		panic(err)
	}
}
