package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Fields mirror the reference's stored set for res.lang. display_name,
	// short_time_format and the flag_image fields are computed by the reference
	// and are deliberately not modelled; this is the slice the i18n layer reads
	// for the active language and its formatting defaults.
	resLangFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"code":          registry.NewField("code", "char", "Locale Code", true, false, true, "", "", "", "", nil),
		"iso_code":      registry.NewField("iso_code", "char", "ISO code", false, false, true, "", "", "", "", nil),
		"url_code":      registry.NewField("url_code", "char", "URL Code", false, false, true, "", "", "", "", nil),
		"direction":     registry.NewField("direction", "selection", "Direction", false, false, true, "", "", "", "", nil),
		"date_format":   registry.NewField("date_format", "char", "Date Format", false, false, true, "", "", "", "", nil),
		"time_format":   registry.NewField("time_format", "char", "Time Format", false, false, true, "", "", "", "", nil),
		"week_start":    registry.NewField("week_start", "selection", "First Day of Week", false, false, true, "", "", "", "", nil),
		"grouping":      registry.NewField("grouping", "char", "Separator Format", false, false, true, "", "", "", "", nil),
		"decimal_point": registry.NewField("decimal_point", "char", "Decimal Separator", false, false, true, "", "", "", "", nil),
		"thousands_sep": registry.NewField("thousands_sep", "char", "Thousands Separator", false, false, true, "", "", "", "", nil),
		"active":        registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", nil),
		"create_date":   registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}

	// The reference models both of these as selections, so a write outside the
	// allowed set is rejected rather than stored.
	resLangFields["direction"].SetSelection(
		"ltr", "Left-to-Right",
		"rtl", "Right-to-Left",
	)
	resLangFields["week_start"].SetSelection(
		"1", "Monday",
		"2", "Tuesday",
		"3", "Wednesday",
		"4", "Thursday",
		"5", "Friday",
		"6", "Saturday",
		"7", "Sunday",
	)

	if err := registry.GetRegistry().Register(
		registry.NewModel("res.lang", "res_lang", "Languages", "", resLangFields),
	); err != nil {
		panic(err)
	}
}
