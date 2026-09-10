package models

import "github.com/buya-v/godo/internal/orm/registry"

func init() {
	crmStageFields := map[string]*registry.Field{
		"id":           registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":         registry.NewField("name", "char", "Stage Name", true, false, false, "", "", "", "", nil).SetTranslate(true),
		"sequence":     registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		"fold":         registry.NewField("fold", "boolean", "Folded in Pipeline", false, false, false, "", "", "", "", nil),
		"is_won":       registry.NewField("is_won", "boolean", "Is Won Stage", false, false, false, "", "", "", "", nil),
		"requirements": registry.NewField("requirements", "text", "Requirements", false, false, false, "", "", "", "", nil).SetTranslate(true),
		"team_id":      registry.NewField("team_id", "many2one", "Sales Team", false, false, false, "crm.team", "", "", "", nil),
		"create_date":  registry.NewField("create_date", "datetime", "Created At", false, true, false, "", "", "", "", nil),
		"write_date":   registry.NewField("write_date", "datetime", "Updated At", false, true, false, "", "", "", "", nil),
		"create_uid":   registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":    registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	if err := registry.GetRegistry().Register(
		registry.NewModel("crm.stage", "crm_stage", "CRM Stages", "", crmStageFields),
	); err != nil {
		panic(err)
	}
}
