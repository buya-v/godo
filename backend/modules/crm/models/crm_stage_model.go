package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	crmStageFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Stage Name", true, false, true, "", "", "", "", nil).SetTranslate(true),
		"sequence":     registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", nil),
		"fold":         registry.NewField("fold", "boolean", "Folded in Pipeline", false, false, true, "", "", "", "", nil),
		"is_won":       registry.NewField("is_won", "boolean", "Is Won Stage", false, false, true, "", "", "", "", nil),
		"requirements": registry.NewField("requirements", "text", "Requirements", false, false, true, "", "", "", "", nil).SetTranslate(true),
		"team_id":      registry.NewField("team_id", "many2one", "Sales Team", false, false, true, "crm.team", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created on", false, true, true, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Last Updated on", false, true, true, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, true, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, true, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.stage", "crm_stage", "CRM Stages", "", crmStageFields),
	); err != nil {
		panic(err)
	}
}
