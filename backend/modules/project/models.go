package project

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// Project model
	projectFields := map[string]*registry.Field{
		// display_name is what the reference's project list shows (its name column
		// is declared column-invisible); computed from name, never stored.
		"display_name": registry.NewField("display_name", "char", "Display Name", false, true, false, "", "", "", "_compute_display_name", []string{"name"}),
		"name":         registry.NewField("name", "char", "Project Name", true, false, true, "", "", "", "", []string{}),
		"partner_id":   registry.NewField("partner_id", "many2one", "Customer", false, false, true, "res.partner", "", "", "", []string{}),
		"user_id":      registry.NewField("user_id", "many2one", "Project Manager", false, false, true, "res.users", "", "", "", []string{}),
		"date_start":   registry.NewField("date_start", "date", "Start Date", false, false, true, "", "", "", "", []string{}),
		// APP-PROJ-001e: the reference's project.project end date is `date`
		// ('Expiration Date', DATE), not date_end.
		"date":        registry.NewField("date", "date", "Expiration Date", false, false, true, "", "", "", "", []string{}),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"description": registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
		"color":       registry.NewField("color", "integer", "Color Index", false, false, true, "", "", "", "", []string{}),
		"company_id":  registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		// privacy_visibility is the reference's required selection with string
		// "Visibility"; values, labels and the 'portal' column default are read
		// from the pinned reference's fields_get/default_get by
		// TestProjectAccessDifferential. Follower-only *enforcement* is not
		// implemented: see migration 000008 and MATRIX.md APP-PROJ-001.
		"privacy_visibility": registry.NewField("privacy_visibility", "selection", "Visibility", true, false, true, "", "", "", "", []string{}).
			SetSelection(
				"followers", "Invited internal users (private)",
				"employees", "All internal users",
				"portal", "Invited portal users and all internal users (public)",
			),
	}
	projectModel := registry.NewModel("project.project", "project_project", "Project", "project", projectFields)
	reg.Register(projectModel)

	// Project Stage model
	stageFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Stage Name", true, false, true, "", "", "", "", []string{}),
		"sequence":   registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"fold":       registry.NewField("fold", "boolean", "Folded in Kanban", false, false, true, "", "", "", "", []string{}),
		"project_id": registry.NewField("project_id", "many2one", "Project", false, false, true, "project.project", "", "", "", []string{}),
	}
	stageModel := registry.NewModel("project.task.stage", "project_task_stage", "Task Stage", "project", stageFields)
	reg.Register(stageModel)

	// Task model
	taskFields := map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Task Title", true, false, true, "", "", "", "", []string{}),
		"project_id": registry.NewField("project_id", "many2one", "Project", true, false, true, "project.project", "", "", "", []string{}),
		"stage_id":   registry.NewField("stage_id", "many2one", "Stage", false, false, true, "project.task.stage", "", "", "", []string{}),
		// The reference declares project.task assignees as a many2many to
		// res.users named "Assignees"; the link table is shared with the
		// reference's per-user personal stages, but only the task<->user link
		// is modelled here (APP-PROJ-001d).
		"user_ids":   registry.NewField("user_ids", "many2many", "Assignees", false, false, true, "res.users", "", "", "", []string{}).SetRelationTable("project_task_user_rel", "task_id", "user_id"),
		"partner_id": registry.NewField("partner_id", "many2one", "Customer", false, false, true, "res.partner", "", "", "", []string{}),
		// APP-PROJ-001e: the reference has no project.task.date_start (its
		// nearest field, date_assign, is a readonly assignment timestamp, not a
		// user-entered start date -- recorded divergence) and no progress
		// column, so both are dropped. date_end is the reference's 'Ending
		// Date' DATETIME, not the DATE godo declared.
		"date_end":        registry.NewField("date_end", "datetime", "Ending Date", false, false, true, "", "", "", "", []string{}),
		"date_deadline":   registry.NewField("date_deadline", "datetime", "Deadline", false, false, true, "", "", "", "", []string{}),
		"allocated_hours": registry.NewField("allocated_hours", "float", "Allocated Hours", false, false, true, "", "", "", "", []string{}),
		"priority":        registry.NewField("priority", "selection", "Priority", false, false, true, "", "", "", "", []string{}),
		"sequence":        registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"state":           registry.NewField("state", "selection", "State", false, false, true, "", "", "", "", []string{}),
		"description":     registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
		"active":          registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"color":           registry.NewField("color", "integer", "Color Index", false, false, true, "", "", "", "", []string{}),
		"company_id":      registry.NewField("company_id", "many2one", "Organisation", false, false, true, "res.company", "", "", "", []string{}),
		"depend_on_ids":   registry.NewField("depend_on_ids", "many2many", "Dependencies", false, false, true, "project.task", "", "", "", []string{}).SetRelationTable("project_task_dependency_rel", "task_id", "depend_on_id"),
	}
	taskModel := registry.NewModel("project.task", "project_task", "Task", "project", taskFields)
	reg.Register(taskModel)
}
