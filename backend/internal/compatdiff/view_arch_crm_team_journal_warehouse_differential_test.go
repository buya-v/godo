package compatdiff

import "testing"

// VIEW-001 slice 3: the same differential arch comparison the res.partner,
// sale.order/product.product and account.move/res.users/res.company/
// project.project fixtures apply is extended to crm.stage, crm.team,
// account.journal and stock.warehouse. For each model the list, form and search
// view is fetched from the pinned Odoo 18 reference with get_views and from
// godo's GET /api/v1/views/<model>/<type>; each side's served field set and the
// recorded differences in both directions are pinned by content, and every
// field the reference shows that godo registers and does not statically hide
// must be shown by godo.
//
// Fields the reference shows that godo does not register (crm.stage team_count,
// crm.team alias_id/*assignment*/alias_name, account.journal autocheck_on_post/
// currency_id/journal_group_ids/sequence, ...) or that the reference itself
// statically hides are recorded as reference-only and are REF-001/other-
// capability work, not a VIEW-001 gap; fields godo serves that the reference
// arch does not declare (crm.stage fold/sequence, crm.team alias_email/
// company_id, account.journal default_account_id, stock.warehouse code/
// company_id) are recorded as godo-only extensions. Nothing is created on
// either side.
//
// The gaps this fixture closes -- crm.stage's missing search arch and its
// is_won default column, account.journal's default column order and missing
// search arch, stock.warehouse's missing partner_id default column and search
// arch, and crm.team's missing search arch -- are fixed in module migrations
// 000005 (crm), 000006 (accounting) and 000010 (inventory) plus the crm,
// accounting and inventory module view XML.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const (
	view001CRMStageModel       = "crm.stage"
	view001CRMTeamModel        = "crm.team"
	view001AccountJournalModel = "account.journal"
	view001StockWarehouseModel = "stock.warehouse"
)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after migrations
// 000005/000006/000010 and the module view XML. registeredHidden is the subset
// of the reference's declared set that godo registers but the reference
// statically hides, so the gap assertion must not demand it.
var view001CRMTeamJournalWarehouseArches = []view001ArchPin{

	{
		model:    "crm.stage",
		viewType: "list",
		reference: []string{
			"is_won", "name", "sequence", "team_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"fold", "is_won", "name", "sequence", "team_id",
		},
		referenceOnly: []string{},
		godoOnly: []string{
			"fold",
		},
		defaultVisible: []string{
			"sequence", "name", "is_won", "team_id",
		},
	},
	{
		model:    "crm.stage",
		viewType: "form",
		reference: []string{
			"fold", "is_won", "name", "requirements", "team_count", "team_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"fold", "is_won", "name", "requirements", "sequence", "team_id",
		},
		referenceOnly: []string{
			"team_count",
		},
		godoOnly: []string{
			"sequence",
		},
	},
	{
		model:    "crm.stage",
		viewType: "search",
		reference: []string{
			"is_won", "name", "sequence", "team_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"is_won", "name", "sequence", "team_id",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},
	{
		model:    "crm.team",
		viewType: "list",
		reference: []string{
			"active", "alias_id", "name", "sequence", "user_id",
		},
		registeredHidden: []string{
			"active",
		},
		godo: []string{
			"active", "alias_email", "name", "sequence", "user_id",
		},
		referenceOnly: []string{
			"alias_id",
		},
		godoOnly: []string{
			"alias_email",
		},
		defaultVisible: []string{
			"sequence", "name", "user_id",
		},
	},
	{
		model:    "crm.team",
		viewType: "form",
		reference: []string{
			"active", "alias_contact", "alias_domain_id", "alias_id", "alias_name",
			"assignment_auto_enabled", "assignment_domain", "assignment_enabled",
			"assignment_max", "assignment_optout", "crm_team_member_ids",
			"currency_id", "invoiced_target", "is_membership_multi",
			"lead_all_assigned_month_count", "lead_all_assigned_month_exceeded",
			"member_company_ids", "member_ids", "member_warning", "name",
			"sequence", "use_leads", "use_opportunities", "user_id",
		},
		registeredHidden: []string{
			"active", "sequence",
		},
		godo: []string{
			"active", "alias_email", "company_id", "invoiced_target", "member_ids",
			"name", "user_id",
		},
		referenceOnly: []string{
			"alias_contact", "alias_domain_id", "alias_id", "alias_name",
			"assignment_auto_enabled", "assignment_domain", "assignment_enabled",
			"assignment_max", "assignment_optout", "crm_team_member_ids",
			"currency_id", "is_membership_multi", "lead_all_assigned_month_count",
			"lead_all_assigned_month_exceeded", "member_company_ids",
			"member_warning", "sequence", "use_leads", "use_opportunities",
		},
		godoOnly: []string{
			"alias_email", "company_id",
		},
	},
	{
		model:    "crm.team",
		viewType: "search",
		reference: []string{
			"member_ids", "name", "user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"member_ids", "name", "user_id",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},
	{
		model:    "account.journal",
		viewType: "list",
		reference: []string{
			"active", "autocheck_on_post", "code", "company_id", "currency_id",
			"default_account_id", "journal_group_ids", "name", "sequence", "type",
		},
		registeredHidden: []string{
			"company_id",
		},
		godo: []string{
			"active", "code", "company_id", "default_account_id", "name", "type",
		},
		referenceOnly: []string{
			"autocheck_on_post", "currency_id", "journal_group_ids", "sequence",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"name", "type", "code", "default_account_id",
		},
	},
	{
		model:    "account.journal",
		viewType: "form",
		reference: []string{
			"account_control_ids", "active", "alias_domain_id", "alias_id",
			"alias_name", "autocheck_on_post", "available_payment_method_ids",
			"bank_account_id", "bank_id", "bank_statements_source", "code",
			"company_id", "company_partner_id", "country_code", "currency_id",
			"default_account_type", "display_alias_fields",
			"inbound_payment_method_line_ids", "invoice_reference_model",
			"invoice_reference_type", "name", "outbound_payment_method_line_ids",
			"payment_sequence", "refund_sequence", "selected_payment_method_codes",
			"type",
		},
		registeredHidden: []string{
			"active", "company_id",
		},
		godo: []string{
			"active", "code", "company_id", "default_account_id", "name", "type",
		},
		referenceOnly: []string{
			"account_control_ids", "alias_domain_id", "alias_id", "alias_name",
			"autocheck_on_post", "available_payment_method_ids", "bank_account_id",
			"bank_id", "bank_statements_source", "company_partner_id",
			"country_code", "currency_id", "default_account_type",
			"display_alias_fields", "inbound_payment_method_line_ids",
			"invoice_reference_model", "invoice_reference_type",
			"outbound_payment_method_line_ids", "payment_sequence",
			"refund_sequence", "selected_payment_method_codes",
		},
		godoOnly: []string{
			"default_account_id",
		},
	},
	{
		model:    "account.journal",
		viewType: "search",
		reference: []string{
			"name",
		},
		registeredHidden: []string{},
		godo: []string{
			"name",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},
	{
		model:    "stock.warehouse",
		viewType: "list",
		reference: []string{
			"active", "name", "partner_id", "sequence",
		},
		registeredHidden: []string{
			"active",
		},
		godo: []string{
			"active", "code", "company_id", "name", "partner_id",
		},
		referenceOnly: []string{
			"sequence",
		},
		godoOnly: []string{
			"code", "company_id",
		},
		defaultVisible: []string{
			"name", "partner_id",
		},
	},
	{
		model:    "stock.warehouse",
		viewType: "form",
		reference: []string{
			"active", "code", "company_id", "name", "partner_id",
		},
		registeredHidden: []string{
			"active", "company_id",
		},
		godo: []string{
			"active", "code", "company_id", "name", "partner_id",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},
	{
		model:    "stock.warehouse",
		viewType: "search",
		reference: []string{
			"name",
		},
		registeredHidden: []string{},
		godo: []string{
			"name",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},
}

// TestDifferentialViewArchCRMTeamJournalWarehouse extends the res.partner,
// sale.order/product.product, account.move/res.users/res.company/project.project
// and crm/project/stock arches to crm.stage, crm.team, account.journal and
// stock.warehouse.
func TestDifferentialViewArchCRMTeamJournalWarehouse(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing crm.stage, crm.team, account.journal and stock.warehouse list/form/search arches against the pinned reference", view001Capability)

	view001RunArchPins(t, h,
		[]string{view001CRMStageModel, view001CRMTeamModel, view001AccountJournalModel, view001StockWarehouseModel},
		view001CRMTeamJournalWarehouseArches)
}
