package compatdiff

import "testing"

// VIEW-001 slice 5: the same differential arch comparison the res.partner,
// sale.order/product.product, account.move/res.users/res.company/
// project.project, crm.stage/crm.team/account.journal/stock.warehouse and
// account.account/crm.tag/crm.lost.reason/project.task.stage fixtures apply is
// extended to account.move.line, stock.location, stock.move and stock.quant. For
// each model the list, form and search view is fetched from the pinned Odoo 18
// reference with get_views and from godo's GET /api/v1/views/<model>/<type>;
// each side's served field set and the recorded differences in both directions
// are pinned by content, and every field the reference shows that godo registers
// and does not statically hide must be shown by godo.
//
// None of these four models is a REF-001 generation rename, so every pin reads
// the reference under its own model name. All four have no search view on godo,
// so those types are recorded as godoAbsent, not created.
//
// Fields the reference shows that godo does not register (account.move.line
// account_type/amount_currency/date_maturity/currency_id/journal_id/matching_number/
// move_name/ref/sequence/tax_ids/tax_tag_ids/..., stock.location is_empty and the
// inventory-date/comment/replenish columns, stock.move date_deadline/origin/
// product_uom_category_id/sequence, stock.quant available_quantity/cost_method/
// currency_id/id/inventory_quantity_auto_apply/tracking/value/...) are recorded
// as reference-only and are REF-001/other-capability work, not a VIEW-001 gap;
// fields godo serves that the reference arch does not declare
// (account.move.line account_id, stock.move quantity/reference, stock.quant
// quantity) are recorded as godo-only extensions. Nothing is created on either
// side.
//
// The reference declares account.move.line list product_id and balance
// optional="hide" (and column_invisible for move_id/company_id), so those
// registered fields are recorded as registered-hidden; the default-visible
// column comparison is what closes the gaps below.
//
// The gaps this fixture closes -- account.move.line's list showing
// move_id/account_id/balance by default where the reference shows only
// date/partner_id/name/debit/credit, stock.location's list showing
// company_id/active where the reference shows only complete_name/usage,
// stock.move's list showing date/reference/location_id/location_dest_id/quantity
// where the reference shows only product_id/product_uom_qty/state, and
// stock.quant's list showing product_id before location_id plus quantity and
// company_id where the reference shows location_id/product_id/reserved_quantity
// in that order -- are fixed in module migrations 000008/000009 (accounting)
// and 000011 (inventory) plus the accounting and inventory module view XML,
// with each module manifest version bumped so `godo module upgrade` applies the
// migration.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const (
	view001AccountMoveLineModel = "account.move.line"
	view001StockLocationModel   = "stock.location"
	view001StockMoveModel       = "stock.move"
	view001StockQuantModel      = "stock.quant"
)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after migrations
// 000008/000009 (accounting), 000011 (inventory) and the module view XML.
// registeredHidden is the subset of the reference's declared set that godo
// registers but the reference statically hides (invisible/column_invisible or
// optional="hide"), so the gap assertion must not demand it. godoAbsent records
// a view type godo does not serve at all.
var view001MoveLineLocationMoveQuantArches = []view001ArchPin{

	{
		model:    "account.move.line",
		viewType: "list",
		reference: []string{
			"account_type", "amount_currency", "amount_residual",
			"amount_residual_currency", "balance", "company_currency_id",
			"company_id", "credit", "currency_id", "date", "date_maturity",
			"debit", "discount_amount_currency", "discount_date", "invoice_date",
			"is_account_reconcile", "is_same_currency", "journal_id",
			"matching_number", "move_id", "move_name", "move_type", "name",
			"parent_state", "partner_id", "product_id", "ref", "sequence",
			"statement_line_id", "tax_ids", "tax_line_id", "tax_tag_ids",
		},
		registeredHidden: []string{
			"company_id", "move_id",
		},
		godo: []string{
			"date", "move_id", "account_id", "partner_id", "name", "debit",
			"credit", "balance", "product_id",
		},
		referenceOnly: []string{
			"account_type", "amount_currency", "amount_residual",
			"amount_residual_currency", "company_currency_id", "company_id",
			"currency_id", "date_maturity", "discount_amount_currency",
			"discount_date", "invoice_date", "is_account_reconcile",
			"is_same_currency", "journal_id", "matching_number", "move_name",
			"move_type", "parent_state", "ref", "sequence",
			"statement_line_id", "tax_ids", "tax_line_id", "tax_tag_ids",
		},
		godoOnly: []string{
			"account_id",
		},
		defaultVisible: []string{
			"date", "partner_id", "name", "debit", "credit",
		},
	},
	{
		model:    "account.move.line",
		viewType: "form",
		reference: []string{
			"account_id", "amount_currency", "balance", "company_id", "credit",
			"currency_id", "date_maturity", "debit", "display_type",
			"full_reconcile_id", "matched_credit_ids", "matched_debit_ids",
			"move_id", "name", "parent_state", "partner_id", "product_id",
			"quantity", "statement_line_id", "tax_ids", "tax_line_id",
		},
		registeredHidden: []string{
			"company_id", "display_type",
		},
		godo: []string{
			"move_id", "account_id", "partner_id", "name", "date",
			"company_id", "debit", "credit", "balance", "product_id",
			"quantity",
		},
		referenceOnly: []string{
			"amount_currency", "currency_id", "date_maturity", "display_type",
			"full_reconcile_id", "matched_credit_ids", "matched_debit_ids",
			"parent_state", "statement_line_id", "tax_ids", "tax_line_id",
		},
		godoOnly: []string{
			"date",
		},
	},
	{
		model:    "account.move.line",
		viewType: "search",
		reference: []string{
			"account_id", "account_root_id", "account_type", "balance", "date",
			"date_maturity", "discount_date", "invoice_date", "journal_group_id",
			"journal_id", "move_id", "name", "partner_id", "product_category_id",
			"product_id", "reconcile_model_id", "ref", "tax_ids", "tax_line_id",
		},
		registeredHidden: []string{},
		referenceOnly: []string{
			"account_id", "account_root_id", "account_type", "balance", "date",
			"date_maturity", "discount_date", "invoice_date", "journal_group_id",
			"journal_id", "move_id", "name", "partner_id", "product_category_id",
			"product_id", "reconcile_model_id", "ref", "tax_ids", "tax_line_id",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},

	{
		model:    "stock.location",
		viewType: "list",
		reference: []string{
			"active", "company_id", "complete_name", "is_empty", "usage",
		},
		registeredHidden: []string{
			"active", "company_id",
		},
		godo: []string{
			"complete_name", "usage", "company_id", "active",
		},
		referenceOnly: []string{
			"is_empty",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"complete_name", "usage",
		},
	},
	{
		model:    "stock.location",
		viewType: "form",
		reference: []string{
			"active", "comment", "company_id", "cyclic_inventory_frequency",
			"last_inventory_date", "location_id", "name", "next_inventory_date",
			"replenish_location", "scrap_location", "usage",
		},
		registeredHidden: []string{
			"active", "company_id",
		},
		godo: []string{
			"name", "location_id", "company_id", "usage", "active",
		},
		referenceOnly: []string{
			"comment", "cyclic_inventory_frequency", "last_inventory_date",
			"next_inventory_date", "replenish_location", "scrap_location",
		},
		godoOnly: []string{},
	},
	{
		model:            "stock.location",
		viewType:         "search",
		reference:        []string{"complete_name", "location_id", "usage", "warehouse_id"},
		registeredHidden: []string{},
		referenceOnly:    []string{"complete_name", "location_id", "usage", "warehouse_id"},
		godoOnly:         []string{},
		godoAbsent:       true,
	},

	{
		model:    "stock.move",
		viewType: "list",
		reference: []string{
			"company_id", "date", "date_deadline", "location_dest_id",
			"location_id", "origin", "picking_id", "product_id",
			"product_uom_qty", "sequence", "state",
		},
		registeredHidden: []string{
			"company_id", "date", "location_dest_id", "location_id",
			"picking_id",
		},
		godo: []string{
			"date", "reference", "product_id", "location_id",
			"location_dest_id", "product_uom_qty", "quantity", "state",
		},
		referenceOnly: []string{
			"company_id", "date_deadline", "origin", "picking_id", "sequence",
		},
		godoOnly: []string{
			"quantity", "reference",
		},
		defaultVisible: []string{
			"product_id", "product_uom_qty", "state",
		},
	},
	{
		model:    "stock.move",
		viewType: "form",
		reference: []string{
			"company_id", "date", "date_deadline", "location_dest_id",
			"location_id", "name", "product_id", "product_uom_category_id",
			"product_uom_qty", "reference", "state",
		},
		registeredHidden: []string{
			"company_id", "name",
		},
		godo: []string{
			"state", "product_id", "product_uom_qty", "quantity", "location_id",
			"location_dest_id", "date", "name", "reference", "company_id",
		},
		referenceOnly: []string{
			"date_deadline", "product_uom_category_id",
		},
		godoOnly: []string{
			"quantity",
		},
	},
	{
		model:            "stock.move",
		viewType:         "search",
		reference:        []string{"origin", "partner_id", "product_id"},
		registeredHidden: []string{},
		referenceOnly:    []string{"origin", "partner_id", "product_id"},
		godoOnly:         []string{},
		godoAbsent:       true,
	},

	{
		model:    "stock.quant",
		viewType: "list",
		reference: []string{
			"available_quantity", "company_id", "cost_method", "create_date",
			"currency_id", "id", "inventory_quantity_auto_apply", "location_id",
			"lot_properties", "product_categ_id", "product_id",
			"reserved_quantity", "storage_category_id", "tracking", "value",
			"write_date",
		},
		registeredHidden: []string{
			"company_id",
		},
		godo: []string{
			"product_id", "location_id", "quantity", "reserved_quantity",
			"company_id",
		},
		referenceOnly: []string{
			"available_quantity", "cost_method", "create_date", "currency_id",
			"id", "inventory_quantity_auto_apply", "lot_properties",
			"product_categ_id", "storage_category_id", "tracking", "value",
			"write_date",
		},
		godoOnly: []string{
			"quantity",
		},
		defaultVisible: []string{
			"location_id", "product_id", "reserved_quantity",
		},
	},
	{
		model:    "stock.quant",
		viewType: "form",
		reference: []string{
			"available_quantity", "company_id", "location_id", "product_id",
			"quantity", "reserved_quantity", "tracking",
		},
		registeredHidden: []string{
			"company_id",
		},
		godo: []string{
			"product_id", "location_id", "quantity", "reserved_quantity",
			"company_id",
		},
		referenceOnly: []string{
			"available_quantity", "tracking",
		},
		godoOnly: []string{},
	},
	{
		model:    "stock.quant",
		viewType: "search",
		reference: []string{
			"inventory_date", "location_id", "lot_properties", "product_categ_id",
			"product_id", "product_tmpl_id", "user_id", "warehouse_id",
		},
		registeredHidden: []string{},
		referenceOnly: []string{
			"inventory_date", "location_id", "lot_properties", "product_categ_id",
			"product_id", "product_tmpl_id", "user_id", "warehouse_id",
		},
		godoOnly:   []string{},
		godoAbsent: true,
	},
}

// TestDifferentialViewArchMoveLineLocationMoveQuant extends the pinned
// list/form/search arch comparison to account.move.line, stock.location,
// stock.move and stock.quant.
func TestDifferentialViewArchMoveLineLocationMoveQuant(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing account.move.line, stock.location, stock.move and stock.quant list/form/search arches against the pinned reference", view001Capability)

	view001RunArchPins(t, h,
		[]string{
			view001AccountMoveLineModel, view001StockLocationModel,
			view001StockMoveModel, view001StockQuantModel,
		},
		view001MoveLineLocationMoveQuantArches)
}
