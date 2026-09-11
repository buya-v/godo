package models

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// ir.workflow - Workflow definitions
	workflowFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", []string{}),
		"name":        registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", []string{}),
		"model":       registry.NewField("model", "char", "Model", true, false, true, "", "", "Target model for this workflow", "", []string{}),
		"state_field": registry.NewField("state_field", "char", "State Field", false, false, true, "", "", "Field that holds the state value", "", []string{}),
		"active":      registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		// The inverse column is ir_workflow_state.workflow_id, not the state_id
		// the name-based guess produces, so it must be declared. "workflow_id"
		// was already being passed here -- into the `help` argument, which had
		// no effect, because there was nowhere to declare an inverse.
		"state_ids":   registry.NewField("state_ids", "one2many", "States", false, false, false, "ir.workflow.state", "", "", "", []string{}).SetRelationField("workflow_id"),
		"create_date": registry.NewField("create_date", "datetime", "Created", false, true, true, "", "", "", "", []string{}),
		"write_date":  registry.NewField("write_date", "datetime", "Updated", false, true, true, "", "", "", "", []string{}),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	workflowModel := registry.NewModel("ir.workflow", "ir_workflow", "Workflow", "base", workflowFields)
	reg.Register(workflowModel)

	// ir.workflow.state - Workflow states
	stateFields := map[string]*registry.Field{
		"id":          registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", []string{}),
		"workflow_id": registry.NewField("workflow_id", "many2one", "Workflow", true, false, true, "ir.workflow", "", "", "", []string{}),
		"name":        registry.NewField("name", "char", "Value", true, false, true, "", "", "State value used in records", "", []string{}),
		"label":       registry.NewField("label", "char", "Label", true, false, true, "", "", "Display label for the state", "", []string{}),
		"sequence":    registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"description": registry.NewField("description", "text", "Description", false, false, true, "", "", "", "", []string{}),
		"fold":        registry.NewField("fold", "boolean", "Folded in Kanban", false, false, true, "", "", "", "", []string{}),
		"is_start":    registry.NewField("is_start", "boolean", "Initial State", false, false, true, "", "", "New records start in this state", "", []string{}),
		"is_terminal": registry.NewField("is_terminal", "boolean", "Terminal State", false, false, true, "", "", "No further transitions from this state", "", []string{}),
		"create_date": registry.NewField("create_date", "datetime", "Created", false, true, true, "", "", "", "", []string{}),
		"write_date":  registry.NewField("write_date", "datetime", "Updated", false, true, true, "", "", "", "", []string{}),
		"create_uid":  registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":   registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	stateModel := registry.NewModel("ir.workflow.state", "ir_workflow_state", "Workflow State", "base", stateFields)
	reg.Register(stateModel)

	// ir.workflow.transition - Workflow transitions
	transitionFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", []string{}),
		"workflow_id":   registry.NewField("workflow_id", "many2one", "Workflow", true, false, true, "ir.workflow", "", "", "", []string{}),
		"name":          registry.NewField("name", "char", "Name", true, false, true, "", "", "Button label for this transition", "", []string{}),
		"from_state_id": registry.NewField("from_state_id", "many2one", "From State", true, false, true, "ir.workflow.state", "", "", "", []string{}),
		"to_state_id":   registry.NewField("to_state_id", "many2one", "To State", true, false, true, "ir.workflow.state", "", "", "", []string{}),
		"condition":     registry.NewField("condition", "text", "Condition", false, false, true, "", "", "Domain condition as JSON", "", []string{}),
		"action_type":   registry.NewField("action_type", "selection", "Action Type", false, false, true, "", "", "", "", []string{}).SetSelection("update_fields", "Update Fields", "call_method", "Call Method", "send_email", "Send Email"),
		"action_data":   registry.NewField("action_data", "text", "Action Data", false, false, true, "", "", "JSON with action parameters", "", []string{}),
		"group_ids":     registry.NewField("group_ids", "many2many", "Allowed Groups", false, false, true, "res.groups", "", "", "", []string{}).SetRelationTable("ir_workflow_transition_group_rel", "transition_id", "group_id"),
		"sequence":      registry.NewField("sequence", "integer", "Sequence", false, false, true, "", "", "", "", []string{}),
		"active":        registry.NewField("active", "boolean", "Active", false, false, true, "", "", "", "", []string{}),
		"create_date":   registry.NewField("create_date", "datetime", "Created", false, true, true, "", "", "", "", []string{}),
		"write_date":    registry.NewField("write_date", "datetime", "Updated", false, true, true, "", "", "", "", []string{}),
		"create_uid":    registry.NewField("create_uid", "many2one", "Created by", false, true, false, "res.users", "", "", "", nil),
		"write_uid":     registry.NewField("write_uid", "many2one", "Last Updated by", false, true, false, "res.users", "", "", "", nil),
	}
	transitionModel := registry.NewModel("ir.workflow.transition", "ir_workflow_transition", "Workflow Transition", "base", transitionFields)
	reg.Register(transitionModel)

	// ir.workflow.history - Transition audit log
	historyFields := map[string]*registry.Field{
		"id":            registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", []string{}),
		"workflow_id":   registry.NewField("workflow_id", "many2one", "Workflow", true, false, true, "ir.workflow", "", "", "", []string{}),
		"model":         registry.NewField("model", "char", "Model", true, false, true, "", "", "", "", []string{}),
		"record_id":     registry.NewField("record_id", "integer", "Record ID", true, false, true, "", "", "", "", []string{}),
		"from_state":    registry.NewField("from_state", "char", "From State", false, false, true, "", "", "", "", []string{}),
		"to_state":      registry.NewField("to_state", "char", "To State", true, false, true, "", "", "", "", []string{}),
		"transition_id": registry.NewField("transition_id", "many2one", "Transition", false, false, true, "ir.workflow.transition", "", "", "", []string{}),
		"user_id":       registry.NewField("user_id", "many2one", "User", false, false, true, "res.users", "", "", "", []string{}),
		"reason":        registry.NewField("reason", "text", "Reason", false, false, true, "", "", "", "", []string{}),
		"create_date":   registry.NewField("create_date", "datetime", "Date", false, true, true, "", "", "", "", []string{}),
	}
	historyModel := registry.NewModel("ir.workflow.history", "ir_workflow_history", "Workflow History", "base", historyFields)
	reg.Register(historyModel)
}
