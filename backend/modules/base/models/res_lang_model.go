package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	// Fields mirror the reference's stored set for res.lang. display_name,
	// short_time_format and the flag_image fields are computed by the reference
	// and are deliberately not modelled; this is the slice the i18n layer reads
	// for the active language and its formatting defaults.
	resLangFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":          registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"code":          registry.NewField("code", "char", "Locale Code", true, false, false, "", "", "", "", nil),
		"iso_code":      registry.NewField("iso_code", "char", "ISO code", false, false, false, "", "", "", "", nil),
		"url_code":      registry.NewField("url_code", "char", "URL Code", false, false, false, "", "", "", "", nil),
		"direction":     registry.NewField("direction", "selection", "Direction", false, false, false, "", "", "", "", nil),
		"date_format":   registry.NewField("date_format", "char", "Date Format", false, false, false, "", "", "", "", nil),
		"time_format":   registry.NewField("time_format", "char", "Time Format", false, false, false, "", "", "", "", nil),
		"week_start":    registry.NewField("week_start", "selection", "First Day of Week", false, false, false, "", "", "", "", nil),
		"grouping":      registry.NewField("grouping", "char", "Separator Format", false, false, false, "", "", "", "", nil),
		"decimal_point": registry.NewField("decimal_point", "char", "Decimal Separator", false, false, false, "", "", "", "", nil),
		"thousands_sep": registry.NewField("thousands_sep", "char", "Thousands Separator", false, false, false, "", "", "", "", nil),
		"active":        registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
		"create_date":   registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":    registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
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
