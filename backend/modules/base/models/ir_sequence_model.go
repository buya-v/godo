package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	irSequenceFields := map[string]*registry.Field{
		"id":               registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":             registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"code":             registry.NewField("code", "char", "Sequence Code", true, false, true, "", "", "", "", nil),
		"implementation":   registry.NewField("implementation", "selection", "Implementation", false, false, true, "", "", "", "", nil).SetSelection("standard", "Standard", "no_gap", "No gap"),
		"prefix":           registry.NewField("prefix", "char", "Prefix", false, false, true, "", "", "", "", nil),
		"suffix":           registry.NewField("suffix", "char", "Suffix", false, false, true, "", "", "", "", nil),
		"padding":          registry.NewField("padding", "integer", "Padding", false, false, true, "", "", "", "", nil),
		"number_next":      registry.NewField("number_next", "integer", "Next Number", false, false, true, "", "", "", "", nil),
		"number_increment": registry.NewField("number_increment", "integer", "Increment", false, false, true, "", "", "", "", nil),
		"company_id":       registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", nil),
		"use_date_range":   registry.NewField("use_date_range", "boolean", "Use Date Range", false, false, true, "", "", "", "", nil),
		"active":           registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":      registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":       registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":       registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":        registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.sequence", "ir_sequence", "Sequence", "", irSequenceFields),
	); err != nil {
		panic(err)
	}
}
