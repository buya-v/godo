package compatdiff

import "testing"

// VIEW-001 slice 4: the same differential arch comparison the res.partner,
// sale.order/product.product, account.move/res.users/res.company/
// project.project and crm.stage/crm.team/account.journal/stock.warehouse
// fixtures apply is extended to account.account, crm.tag, crm.lost.reason and
// project.task.stage. For each model the list, form and search view is fetched
// from the pinned Odoo 18 reference with get_views and from godo's
// GET /api/v1/views/<model>/<type>; each side's served field set and the
// recorded differences in both directions are pinned by content, and every
// field the reference shows that godo registers and does not statically hide
// must be shown by godo.
//
// project.task.stage is a REF-001 generation rename: the reference names the
// model project.task.type, so its pin reads the reference through
// referenceModel (a project.task.stage.get_views call answers "Object
// project.task.stage doesn't exist"). crm.tag, crm.lost.reason and
// project.task.stage have no search view and crm.tag/crm.lost.reason no form
// view on godo; those types are recorded as godoAbsent, not created.
//
// Fields the reference shows that godo does not register (account.account
// currency_id/tag_ids/..., crm.lost.reason leads_count,
// project.task.type user_id/sms_template_id/mail_template_id/project_ids) are
// recorded as reference-only and are REF-001/other-capability work, not a
// VIEW-001 gap; fields godo serves that the reference arch does not declare
// (crm.lost.reason active, project.task.stage sequence/project_id) are recorded
// as godo-only extensions. Nothing is created on either side. APP-ACC-001t
// removed account.account's dead Odoo 15/16 user_type_id/internal_type fields
// and the account.account.type model, so account_type is now a field both sides
// register and render. APP-ACC-001u replaced account.account's godo-only scalar
// company_id with the reference's company_ids many2many, so the list and form
// arches now name a field the reference declares too and company_ids is no
// longer recorded as godo-only.
//
// The reference declares account.account list `reconcile` and `non_trade`
// conditionally (invisible="account_type in (...)"/"... not in (...)") and its
// form `tax_ids` conditionally (invisible="account_type == 'off_balance'"), and
// project.task.type form `sms_template_id`/`mail_template_id`/`project_ids`
// conditionally (invisible="user_id"). Those conditional fields are not added
// to godo's arch; godo already serves reconcile but without the account-type
// condition, which is recorded as a divergence rather than replicated here
// (ListView/SearchView column visibility does not evaluate expressions).
//
// The gaps this fixture closes -- account.account's list showing
// user_type_id/internal_type/company_id by default where the reference shows
// code/name/reconcile (the last since replaced by the reference's company_ids,
// APP-ACC-001u), crm.lost.reason's list showing active by default where
// the reference shows only name, and project.task.stage's list showing
// project_id by default where the reference (project.task.type) shows only
// sequence/name/fold -- are fixed in module migrations 000007 (accounting),
// 000006 (crm) and 000007 (project) plus the accounting, crm and project module
// view XML, with each module manifest version bumped so `godo module upgrade`
// applies the migration.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const (
	view001AccountAccountModel = "account.account"
	view001CRMTagModel         = "crm.tag"
	view001CRMLostReasonModel  = "crm.lost.reason"
	view001ProjectTaskStage    = "project.task.stage"
)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after migrations
// 000007 (accounting), 000006 (crm), 000007 (project) and the module view XML.
// registeredHidden is the subset of the reference's declared set that godo
// registers but the reference statically hides, so the gap assertion must not
// demand it. godoAbsent records a view type godo does not serve at all.
var view001AccountTagLostReasonStageArches = []view001ArchPin{

	{
		model:    "account.account",
		viewType: "list",
		reference: []string{
			"account_type", "allowed_journal_ids", "code", "company_ids",
			"currency_id", "group_id", "internal_group", "name", "non_trade",
			"placeholder_code", "reconcile", "tag_ids", "tax_ids",
		},
		registeredHidden: []string{"company_ids"},
		godo: []string{
			"account_type", "code", "company_ids", "name", "reconcile",
		},
		referenceOnly: []string{
			"allowed_journal_ids", "currency_id",
			"group_id", "internal_group", "non_trade", "placeholder_code",
			"tag_ids", "tax_ids",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"code", "name", "account_type", "reconcile",
		},
	},
	{
		model:    "account.account",
		viewType: "form",
		reference: []string{
			"account_type", "allowed_journal_ids", "code", "company_ids",
			"currency_id", "current_balance", "deprecated", "group_id",
			"internal_group", "name", "placeholder_code",
			"related_taxes_amount", "tag_ids", "tax_ids",
		},
		registeredHidden: []string{"company_ids"},
		godo: []string{
			"account_type", "code", "company_ids", "name", "reconcile",
			"deprecated",
		},
		referenceOnly: []string{
			"allowed_journal_ids", "currency_id",
			"current_balance", "group_id", "internal_group", "placeholder_code",
			"related_taxes_amount", "tag_ids", "tax_ids",
		},
		godoOnly: []string{
			"reconcile",
		},
	},
	{
		model:    "account.account",
		viewType: "search",
		reference: []string{
			"account_type", "name", "root_id",
		},
		registeredHidden: []string{},
		referenceOnly: []string{
			"account_type", "name", "root_id",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},

	{
		model:    "crm.tag",
		viewType: "list",
		reference: []string{
			"color", "name",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "color",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
		defaultVisible: []string{
			"name", "color",
		},
	},
	{
		model:            "crm.tag",
		viewType:         "form",
		reference:        []string{"color", "name"},
		registeredHidden: []string{},
		referenceOnly:    []string{"color", "name"},
		godoOnly:         []string{},
		godoAbsent:       true,
	},
	{
		model:            "crm.tag",
		viewType:         "search",
		reference:        []string{"name"},
		registeredHidden: []string{},
		referenceOnly:    []string{"name"},
		godoOnly:         []string{},
		godoAbsent:       true,
	},

	{
		model:    "crm.lost.reason",
		viewType: "list",
		reference: []string{
			"name",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "active",
		},
		referenceOnly: []string{},
		godoOnly: []string{
			"active",
		},
		defaultVisible: []string{
			"name",
		},
	},
	{
		model:    "crm.lost.reason",
		viewType: "form",
		reference: []string{
			"active", "leads_count", "name",
		},
		registeredHidden: []string{
			"active",
		},
		referenceOnly: []string{
			"active", "leads_count", "name",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},
	{
		model:    "crm.lost.reason",
		viewType: "search",
		reference: []string{
			"name",
		},
		registeredHidden: []string{},
		referenceOnly:    []string{"name"},
		godoOnly:         []string{},
		godoAbsent:       true,
	},

	{
		model:          "project.task.stage",
		referenceModel: "project.task.type",
		viewType:       "list",
		reference: []string{
			"fold", "name", "sequence",
		},
		registeredHidden: []string{},
		godo: []string{
			"sequence", "name", "fold", "project_id",
		},
		referenceOnly: []string{},
		godoOnly: []string{
			"project_id",
		},
		defaultVisible: []string{
			"sequence", "name", "fold",
		},
	},
	{
		model:          "project.task.stage",
		referenceModel: "project.task.type",
		viewType:       "form",
		reference: []string{
			"active", "fold", "mail_template_id", "name", "project_ids",
			"sms_template_id", "user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "sequence", "fold", "project_id",
		},
		referenceOnly: []string{
			"active", "mail_template_id", "project_ids", "sms_template_id",
			"user_id",
		},
		godoOnly: []string{
			"project_id", "sequence",
		},
	},
	{
		model:          "project.task.stage",
		referenceModel: "project.task.type",
		viewType:       "search",
		reference: []string{
			"mail_template_id", "name", "project_ids", "rating_template_id",
			"sms_template_id",
		},
		registeredHidden: []string{},
		referenceOnly: []string{
			"mail_template_id", "name", "project_ids", "rating_template_id",
			"sms_template_id",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},
}

// TestDifferentialViewArchAccountTagLostReasonStage extends the res.partner,
// sale.order/product.product, account.move/res.users/res.company/
// project.project and crm/project/stock/journal/warehouse arches to
// account.account, crm.tag, crm.lost.reason and project.task.stage.
func TestDifferentialViewArchAccountTagLostReasonStage(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing account.account, crm.tag, crm.lost.reason and project.task.stage (reference project.task.type) list/form/search arches against the pinned reference", view001Capability)

	view001RunArchPins(t, h,
		[]string{
			view001AccountAccountModel, view001CRMTagModel,
			view001CRMLostReasonModel, view001ProjectTaskStage,
		},
		view001AccountTagLostReasonStageArches)
}
