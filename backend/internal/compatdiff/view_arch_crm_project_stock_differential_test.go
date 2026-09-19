package compatdiff

import "testing"

// VIEW-001 extension: the same differential arch comparison the res.partner and
// sale.order/product.product fixtures apply is extended to crm.lead,
// project.task and stock.picking. For each model the list, form and search view
// is fetched from the pinned Odoo 18 reference with get_views and from godo's
// GET /api/v1/views/<model>/<type>; each side's served field set and the
// recorded differences in both directions are pinned by content, and every
// field the reference shows that godo registers and does not statically hide
// must be shown by godo. VIEW-003 adds the same pins for crm.lead
// calendar/graph/pivot above and, below, project.task graph/pivot and
// stock.picking kanban/calendar.
//
// Fields the reference shows that godo does not register (activity_state,
// tag_ids on project.task, products_availability, picking_type_code, ...) or
// that the reference itself statically hides are recorded as reference-only and
// are REF-001/other-capability work, not a VIEW-001 gap; fields godo serves
// that the reference arch does not declare (crm activity_ids, project.task
// allocated_hours) are recorded as godo-only extensions. project.task's
// user_ids is the reference field under its own name since APP-PROJ-001d, so it
// is no longer recorded as a godo-only extension. Nothing is created on either
// side.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const (
	view001CRMLeadModel     = "crm.lead"
	view001ProjectTaskModel = "project.task"
	view001StockPicking     = "stock.picking"
)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after migration
// 000044 / the module view XML. registeredHidden is the subset of the
// reference's declared set that godo registers but the reference statically
// hides, so the gap assertion must not demand it.
var view001CRMProjectStockArches = []view001ArchPin{

	{
		model:    view001CRMLeadModel,
		viewType: "list",
		reference: []string{
			"active", "activity_calendar_event_id", "activity_ids",
			"activity_user_id", "campaign_id", "city", "company_currency",
			"company_id", "contact_name", "country_id", "create_date",
			"date_deadline", "email_from", "expected_revenue", "lead_properties",
			"lost_reason_id", "medium_id", "message_needaction",
			"my_activity_date_deadline", "name", "partner_id", "phone",
			"priority", "probability", "referred", "source_id", "stage_id",
			"state_id", "tag_ids", "team_id", "user_company_ids", "user_id",
		},
		registeredHidden: []string{
			"active", "company_id", "date_deadline", "message_needaction",
			"referred",
		},
		godo: []string{
			"activity_ids", "campaign_id", "city", "contact_name",
			"country_id", "create_date", "date_deadline", "email_from",
			"expected_revenue", "lost_reason_id", "medium_id", "name",
			"partner_id", "phone", "priority", "probability", "source_id",
			"stage_id", "state_id", "tag_ids", "team_id", "user_id",
		},
		referenceOnly: []string{
			"active", "activity_calendar_event_id", "activity_user_id",
			"company_currency", "company_id", "lead_properties",
			"message_needaction", "my_activity_date_deadline", "referred",
			"user_company_ids",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"name", "contact_name", "email_from", "user_id",
			"expected_revenue", "stage_id",
		},
	},

	{
		model:    view001CRMLeadModel,
		viewType: "form",
		reference: []string{
			"active", "automated_probability", "campaign_id", "city",
			"company_currency", "company_id", "contact_name", "country_id",
			"date_closed", "date_conversion", "date_deadline", "date_open",
			"day_close", "day_open", "description", "duplicate_lead_count",
			"email_from", "email_state", "expected_revenue", "function",
			"is_automated_probability", "is_blacklisted", "is_partner_visible",
			"lang_active_count", "lang_code", "lang_id", "lead_properties",
			"lost_reason_id", "medium_id", "meeting_display_date",
			"meeting_display_label", "mobile", "mobile_blacklisted", "name",
			"partner_email_update", "partner_id", "partner_is_blacklisted",
			"partner_name", "partner_phone_update", "phone", "phone_blacklisted",
			"phone_state", "priority", "probability", "quotation_count",
			"referred", "sale_amount_total", "sale_order_count",
			"show_enrich_button", "source_id", "stage_id", "state_id", "street",
			"street2", "tag_ids", "team_id", "title", "type", "user_company_ids",
			"user_id", "website", "zip",
		},
		registeredHidden: []string{
			"active", "company_id", "type",
		},
		godo: []string{
			"activity_ids", "campaign_id", "city", "company_id", "contact_name",
			"country_id", "date_closed", "date_deadline", "date_open",
			"day_close", "day_open", "description", "email_from",
			"expected_revenue", "lost_reason_id", "medium_id", "mobile", "name",
			"partner_id", "phone", "priority", "probability", "referred",
			"source_id", "stage_id", "state_id", "street", "tag_ids", "team_id",
			"user_id", "website", "zip",
		},
		referenceOnly: []string{
			"active", "automated_probability", "company_currency",
			"date_conversion", "duplicate_lead_count", "email_state", "function",
			"is_automated_probability", "is_blacklisted", "is_partner_visible",
			"lang_active_count", "lang_code", "lang_id", "lead_properties",
			"meeting_display_date", "meeting_display_label",
			"mobile_blacklisted", "partner_email_update",
			"partner_is_blacklisted", "partner_name", "partner_phone_update",
			"phone_blacklisted", "phone_state", "quotation_count",
			"sale_amount_total", "sale_order_count", "show_enrich_button",
			"street2", "title", "type", "user_company_ids",
		},
		godoOnly: []string{
			"activity_ids",
		},
	},

	{
		model:    view001CRMLeadModel,
		viewType: "search",
		reference: []string{
			"activity_state", "city", "country_id", "lead_properties", "name",
			"partner_id", "phone_mobile_search", "stage_id", "tag_ids",
			"team_id", "user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"city", "country_id", "name", "partner_id", "stage_id", "tag_ids",
			"team_id", "user_id",
		},
		referenceOnly: []string{
			"activity_state", "lead_properties", "phone_mobile_search",
		},
		godoOnly: []string{},
	},

	// VIEW-003: the reference defines a calendar, graph and pivot arch for
	// crm.lead; godo now defines them in modules/crm/data/views.xml from the
	// registered subset of the reference fields. The calendar's date field is
	// godo's registered date_deadline; the reference's activity_date_deadline
	// belongs to the mail module, which godo does not have (recorded
	// divergence). lead_properties, automated_probability, message_bounce and
	// the recurring_revenue_* fields are reference fields godo does not
	// register.
	{
		model:    view001CRMLeadModel,
		viewType: "calendar",
		reference: []string{
			"expected_revenue", "lead_properties", "partner_id", "team_id",
			"user_id",
		},
		registeredHidden: []string{
			"team_id", "user_id",
		},
		godo: []string{
			"expected_revenue", "partner_id", "team_id", "user_id",
		},
		referenceOnly: []string{
			"lead_properties",
		},
		godoOnly: []string{},
	},

	{
		model:    view001CRMLeadModel,
		viewType: "graph",
		reference: []string{
			"automated_probability", "color", "message_bounce",
			"recurring_revenue", "recurring_revenue_monthly",
			"recurring_revenue_monthly_prorated", "recurring_revenue_prorated",
			"stage_id", "user_id",
		},
		registeredHidden: []string{
			"color",
		},
		godo: []string{
			"color", "stage_id", "user_id",
		},
		referenceOnly: []string{
			"automated_probability", "message_bounce", "recurring_revenue",
			"recurring_revenue_monthly", "recurring_revenue_monthly_prorated",
			"recurring_revenue_prorated",
		},
		godoOnly: []string{},
	},

	{
		model:    view001CRMLeadModel,
		viewType: "pivot",
		reference: []string{
			"automated_probability", "color", "create_date", "expected_revenue",
			"message_bounce", "probability", "recurring_revenue",
			"recurring_revenue_monthly", "recurring_revenue_monthly_prorated",
			"recurring_revenue_prorated", "stage_id",
		},
		registeredHidden: []string{
			"color", "probability",
		},
		godo: []string{
			"color", "create_date", "expected_revenue", "probability",
			"stage_id",
		},
		referenceOnly: []string{
			"automated_probability", "message_bounce", "recurring_revenue",
			"recurring_revenue_monthly", "recurring_revenue_monthly_prorated",
			"recurring_revenue_prorated",
		},
		godoOnly: []string{},
	},

	{
		model:    view001ProjectTaskModel,
		viewType: "list",
		reference: []string{
			"activity_ids", "allow_billable", "allow_milestones",
			"closed_subtask_count", "company_id", "date_deadline",
			"date_last_stage_update", "id", "my_activity_date_deadline", "name",
			"partner_id", "personal_stage_type_id", "priority", "project_id",
			"rating_active", "recurrence_id", "sale_line_id", "sequence",
			"stage_id", "state", "subtask_count", "tag_ids", "task_properties",
			"user_ids",
		},
		registeredHidden: []string{
			"company_id", "sequence",
		},
		godo: []string{
			"allocated_hours", "date_deadline", "name", "partner_id",
			"priority", "project_id", "sequence", "stage_id", "state", "user_ids",
		},
		referenceOnly: []string{
			"activity_ids", "allow_billable", "allow_milestones",
			"closed_subtask_count", "company_id", "date_last_stage_update", "id",
			"my_activity_date_deadline", "personal_stage_type_id",
			"rating_active", "recurrence_id", "sale_line_id", "subtask_count",
			"tag_ids", "task_properties",
		},
		godoOnly: []string{
			"allocated_hours",
		},
		defaultVisible: []string{
			"priority", "state", "name", "project_id", "user_ids", "stage_id",
		},
	},

	{
		model:    view001ProjectTaskModel,
		viewType: "form",
		reference: []string{
			"active", "allocated_hours", "allow_billable", "allow_milestones",
			"allow_task_dependencies", "child_ids", "closed_depend_on_count",
			"closed_subtask_count", "company_id", "date_deadline",
			"depend_on_count", "description", "display_in_project",
			"html_field_history_metadata", "is_closed", "milestone_id", "name",
			"parent_id", "partner_id", "personal_stage_type_id", "priority",
			"project_id", "project_sale_order_id", "rating_active", "rating_avg",
			"rating_count", "rating_last_value", "recurrence_id", "sale_line_id",
			"sale_order_id", "sale_order_state", "show_display_in_project",
			"stage_id", "state", "subtask_completion_percentage",
			"subtask_count", "tag_ids", "task_properties", "user_ids",
		},
		registeredHidden: []string{
			"active", "allocated_hours", "company_id", "project_id", "state",
		},
		godo: []string{
			"active", "allocated_hours", "company_id", "date_deadline",
			"description", "name", "partner_id", "priority", "project_id",
			"stage_id", "state", "user_ids",
		},
		referenceOnly: []string{
			"allow_billable", "allow_milestones", "allow_task_dependencies",
			"child_ids", "closed_depend_on_count", "closed_subtask_count",
			"depend_on_count", "display_in_project",
			"html_field_history_metadata", "is_closed", "milestone_id",
			"parent_id", "personal_stage_type_id", "project_sale_order_id",
			"rating_active", "rating_avg", "rating_count", "rating_last_value",
			"recurrence_id", "sale_line_id", "sale_order_id", "sale_order_state",
			"show_display_in_project", "subtask_completion_percentage",
			"subtask_count", "tag_ids", "task_properties",
		},
		godoOnly: []string{},
	},

	{
		model:    view001ProjectTaskModel,
		viewType: "search",
		reference: []string{
			"name", "partner_id", "project_id", "sale_order_id", "stage_id",
			"tag_ids", "task_properties", "user_ids",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "partner_id", "project_id", "stage_id", "user_ids",
		},
		referenceOnly: []string{
			"sale_order_id", "tag_ids", "task_properties",
		},
		godoOnly: []string{},
	},

	// VIEW-003: the reference defines graph and pivot arches for project.task;
	// godo now defines them in modules/project/data/views.xml from the
	// registered subset of the reference fields. color and sequence are
	// registered but the reference arch pins both invisible, so they are
	// recorded as registered-hidden and godo mirrors them. working_hours_open
	// and working_hours_close are reference fields godo does not register, so
	// they are recorded as reference-only divergences; rating_last_value is a
	// reference field godo does not register on the graph.
	{
		model:    view001ProjectTaskModel,
		viewType: "graph",
		reference: []string{
			"color", "project_id", "rating_last_value", "sequence", "stage_id",
			"working_hours_close", "working_hours_open",
		},
		registeredHidden: []string{
			"color", "sequence",
		},
		godo: []string{
			"color", "project_id", "sequence", "stage_id",
		},
		referenceOnly: []string{
			"rating_last_value", "working_hours_close", "working_hours_open",
		},
		godoOnly: []string{},
	},

	{
		model:    view001ProjectTaskModel,
		viewType: "pivot",
		reference: []string{
			"allocated_hours", "color", "project_id", "sequence",
			"working_hours_close", "working_hours_open",
		},
		registeredHidden: []string{
			"color", "sequence",
		},
		godo: []string{
			"allocated_hours", "color", "project_id", "sequence",
		},
		referenceOnly: []string{
			"working_hours_close", "working_hours_open",
		},
		godoOnly: []string{},
	},

	{
		model:    view001StockPicking,
		viewType: "list",
		reference: []string{
			"activity_exception_decoration", "backorder_id", "company_id",
			"date_deadline", "date_done", "json_popover", "name", "origin",
			"partner_id", "picking_type_code", "picking_type_id", "priority",
			"products_availability", "products_availability_state",
			"scheduled_date", "state", "user_id",
		},
		registeredHidden: []string{
			"company_id",
		},
		godo: []string{
			"backorder_id", "date_deadline", "date_done", "name", "origin",
			"partner_id", "picking_type_id", "priority", "scheduled_date",
			"state", "user_id",
		},
		referenceOnly: []string{
			"activity_exception_decoration", "company_id", "json_popover",
			"picking_type_code", "products_availability",
			"products_availability_state",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"priority", "name", "partner_id", "scheduled_date", "origin",
			"state",
		},
	},

	{
		model:    view001StockPicking,
		viewType: "form",
		reference: []string{
			"backorder_id", "company_id", "date_deadline", "date_done",
			"has_packages", "has_scrap_move", "id", "is_locked", "json_popover",
			"location_dest_id", "location_id", "move_ids_without_package",
			"move_type", "name", "note", "origin", "package_level_ids",
			"partner_id", "picking_properties", "picking_type_code",
			"picking_type_entire_packs", "picking_type_id", "priority",
			"products_availability", "products_availability_state", "project_id",
			"return_count", "sale_id", "scheduled_date", "show_check_availability",
			"show_next_pickings", "state", "use_create_lots", "user_id",
		},
		registeredHidden: []string{
			"company_id", "location_dest_id", "location_id",
		},
		godo: []string{
			"backorder_id", "date_deadline", "date_done", "name", "note",
			"origin", "partner_id", "picking_type_id", "priority", "sale_id",
			"scheduled_date", "state", "user_id",
		},
		referenceOnly: []string{
			"company_id", "has_packages", "has_scrap_move", "id", "is_locked",
			"json_popover", "location_dest_id", "location_id",
			"move_ids_without_package", "move_type", "package_level_ids",
			"picking_properties", "picking_type_code",
			"picking_type_entire_packs", "products_availability",
			"products_availability_state", "project_id", "return_count",
			"show_check_availability", "show_next_pickings",
			"use_create_lots",
		},
		godoOnly: []string{},
	},

	{
		model:    view001StockPicking,
		viewType: "search",
		reference: []string{
			"name", "origin", "partner_id", "picking_type_id", "product_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "origin", "partner_id", "picking_type_id",
		},
		referenceOnly: []string{
			"product_id",
		},
		godoOnly: []string{},
	},

	// VIEW-003: the reference defines kanban and calendar arches for
	// stock.picking; godo now defines them in modules/inventory/data/views.xml
	// from the registered subset of the reference fields. picking_properties
	// and json_popover are reference fields godo does not register, and the
	// reference's kanban also drives its progressbar from activity_state, a mail
	// field godo does not register; both are recorded as divergences. The
	// kanban's activity_state is a progressbar attribute rather than a <field>,
	// so it is not part of the field-level declared set this fixture pins.
	{
		model:    view001StockPicking,
		viewType: "kanban",
		reference: []string{
			"activity_ids", "json_popover", "name", "partner_id",
			"picking_properties", "picking_type_id", "priority", "scheduled_date",
			"state", "user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "partner_id", "picking_type_id", "priority",
			"scheduled_date", "state", "user_id",
		},
		referenceOnly: []string{
			"activity_ids", "json_popover", "picking_properties",
		},
		godoOnly: []string{},
	},

	{
		model:    view001StockPicking,
		viewType: "calendar",
		reference: []string{
			"origin", "partner_id", "picking_properties", "picking_type_id",
			"state",
		},
		registeredHidden: []string{},
		godo: []string{
			"origin", "partner_id", "picking_type_id", "state",
		},
		referenceOnly: []string{
			"picking_properties",
		},
		godoOnly: []string{},
	},
}

// TestDifferentialViewArchCRMProjectStock extends the res.partner and
// sale.order/product.product arches to crm.lead, project.task and
// stock.picking.
func TestDifferentialViewArchCRMProjectStock(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing crm.lead, project.task and stock.picking list/form/search arches against the pinned reference", view001Capability)
	t.Logf("VIEW-003: comparing the crm.lead calendar/graph/pivot, project.task graph/pivot and stock.picking kanban/calendar arches against the pinned reference")

	view001RunArchPins(t, h,
		[]string{view001CRMLeadModel, view001ProjectTaskModel, view001StockPicking},
		view001CRMProjectStockArches)
}
