package models

import "github.com/buya-v/godo/internal/orm/registry"

// ir.sequence.date_range mirrors Odoo 18's per-period sequence counters. A
// sequence with use_date_range resolves its next value from the range that
// contains today (creating one when none covers it) rather than from the
// sequence row itself.
func init() {
	irSequenceDateRangeFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"sequence_id": registry.NewField("sequence_id", "many2one", "Sequence", true, false, false, "ir.sequence", "", "", "", nil),
		"date_from":   registry.NewField("date_from", "date", "From", true, false, false, "", "", "", "", nil),
		"date_to":     registry.NewField("date_to", "date", "To", true, false, false, "", "", "", "", nil),
		"number_next": registry.NewField("number_next", "integer", "Next Number", false, false, false, "", "", "", "", nil),
		"create_date": registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":  registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("ir.sequence.date_range", "ir_sequence_date_range", "Sequence Date Range", "", irSequenceDateRangeFields),
	); err != nil {
		panic(err)
	}
}
