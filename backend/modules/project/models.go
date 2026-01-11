package project

import (
	"godo/internal/orm/registry"
)

// RegisterModels registers Project models
func RegisterModels(reg *registry.Registry) {
	// Project model
	projectFields := map[string]*registry.Field{
		"name":        registry.NewField("name", "char", "Project Name", true, false, true, "", "", "", "", []string{}),
		"partner_id":  registry.NewField("partner_id", "many2one", "Customer", false, false, true, "res.partner", "", "", "", []string{}),
		"user_id":     registry.NewField("user_id", "many2one", "Project Manager", false, false, true, "res.users", "", "", "", []string{}),
		"date_start":  registry.NewField("date_start", "date", "Start Date", false, false, true, "", "", "", "", []string{}),
		"date_end":    registry.NewField("date_end", "date", "End Date", false, false, true, "", "", "", "", []string{}),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"description": registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
	}
	projectModel := registry.NewModel("project.project", "project_project", "Project", "base", projectFields)
	reg.Register(projectModel)

	// Task model
	taskFields := map[string]*registry.Field{
		"name":        registry.NewField("name", "char", "Task Title", true, false, true, "", "", "", "", []string{}),
		"project_id":  registry.NewField("project_id", "many2one", "Project", true, false, true, "project.project", "", "", "", []string{}),
		"user_id":     registry.NewField("user_id", "many2one", "Assigned To", false, false, true, "res.users", "", "", "", []string{}),
		"date_start":  registry.NewField("date_start", "datetime", "Start Date", false, false, true, "", "", "", "", []string{}),
		"date_end":    registry.NewField("date_end", "datetime", "End Date", false, false, true, "", "", "", "", []string{}),
		"state":       registry.NewField("state", "selection", "Status", false, false, true, "", "", "", "", []string{}),      // todo, in_progress, done
		"priority":    registry.NewField("priority", "selection", "Priority", false, false, true, "", "", "", "", []string{}), // low, normal, high
		"description": registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
	}
	taskModel := registry.NewModel("project.task", "project_task", "Task", "base", taskFields)
	reg.Register(taskModel)
}
