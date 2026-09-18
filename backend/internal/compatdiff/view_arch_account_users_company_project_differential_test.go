package compatdiff

import (
	"net/http"
	"strings"
	"testing"
)

// VIEW-001 extension: the same differential arch comparison the res.partner and
// sale.order/product.product fixtures apply is extended to account.move,
// res.users, res.company and project.project. For each model the list, form and
// search view is fetched from the pinned Odoo 18 reference with get_views and
// from godo's GET /api/v1/views/<model>/<type>; each side's served field set and
// the recorded differences in both directions are pinned by content, and every
// field the reference shows that godo registers and does not statically hide
// must be shown by godo.
//
// Fields the reference shows that godo does not register (account.move's
// abnormal_*_warning/amount_*_signed, res.users image_1920/mobile/phone/share,
// res.company child_ids/partner_id/sequence/city, project.project
// tag_ids/sale_line_id, ...) or that the reference itself statically hides are
// recorded as reference-only and are REF-001/other-capability work, not a
// VIEW-001 gap; fields godo serves that the reference arch does not declare
// (account.move amount_total/journal_id/partner_id, project.project date_end)
// are recorded as godo-only extensions. Nothing is created on either side.
//
// The gaps this fixture closes -- account.move's missing invoice_date/
// move_type/invoice_origin/amount_residual and search arch, res.users' missing
// lang/name and search arch, res.company's missing form/search arches and its
// email/phone default columns, project.project's name/date_start/date_end/
// active default columns and search arch -- are fixed in migration 000056 and
// the accounting/project module view XML.
//
// The godo URL defaults to http://localhost:8081 in setupAppsRecordAPIHarness
// like every other differential suite; run it against the isolated dev server
// with GODO_URL=http://localhost:8082.

const (
	view001AccountMoveModel    = "account.move"
	view001ResUsersModel       = "res.users"
	view001ResCompanyModel     = "res.company"
	view001ProjectProjectModel = "project.project"
)

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views; godo sets are what the isolated server serves after migration
// 000056 / the module view XML. registeredHidden is the subset of the
// reference's declared set that godo registers but the reference statically
// hides, so the gap assertion must not demand it.
var view001AccountUsersCompanyProjectArches = []view001ArchPin{

	{
		model:    view001AccountMoveModel,
		viewType: "list",
		reference: []string{
			"abnormal_amount_warning", "abnormal_date_warning", "activity_ids",
			"amount_residual_signed", "amount_tax_signed",
			"amount_total_in_currency_signed", "amount_untaxed_in_currency_signed",
			"checked", "company_currency_id", "company_id", "currency_id", "date",
			"duplicated_ref_ids", "invoice_date", "invoice_date_due",
			"invoice_origin", "invoice_partner_display_name", "invoice_user_id",
			"made_sequence_gap", "move_sent_values", "move_type", "name",
			"payment_reference", "payment_state", "ref", "state",
			"status_in_payment", "team_id",
		},
		registeredHidden: []string{
			"company_id", "payment_state", "state",
		},
		godo: []string{
			"amount_total", "date", "invoice_date", "invoice_origin",
			"journal_id", "move_type", "name", "partner_id", "ref", "state",
		},
		referenceOnly: []string{
			"abnormal_amount_warning", "abnormal_date_warning", "activity_ids",
			"amount_residual_signed", "amount_tax_signed",
			"amount_total_in_currency_signed", "amount_untaxed_in_currency_signed",
			"checked", "company_currency_id", "company_id", "currency_id",
			"duplicated_ref_ids", "invoice_date_due", "invoice_partner_display_name",
			"invoice_user_id", "made_sequence_gap", "move_sent_values",
			"payment_reference", "payment_state", "status_in_payment", "team_id",
		},
		godoOnly: []string{"amount_total", "journal_id", "partner_id"},
		defaultVisible: []string{
			"name", "invoice_date", "move_type",
		},
	},

	{
		model:    view001AccountMoveModel,
		viewType: "search",
		reference: []string{
			"amount_total", "date", "invoice_user_id", "journal_group_id",
			"journal_id", "line_ids", "name", "next_payment_date", "partner_id",
			"payment_reference", "ref", "team_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"amount_total", "date", "journal_id", "line_ids", "name",
			"partner_id", "ref",
		},
		referenceOnly: []string{
			"invoice_user_id", "journal_group_id", "next_payment_date",
			"payment_reference", "team_id",
		},
		godoOnly: []string{},
	},

	{
		model:    view001AccountMoveModel,
		viewType: "form",
		reference: []string{
			"abnormal_amount_warning", "abnormal_date_warning", "amount_residual",
			"authorized_transaction_ids", "auto_post", "auto_post_until",
			"bank_partner_id", "checked", "commercial_partner_id",
			"company_currency_id", "company_id", "company_price_include",
			"country_code", "currency_id", "date",
			"delivery_date", "display_inactive_currency_warning", "display_qr_code",
			"duplicated_ref_ids", "expected_currency_rate", "fiscal_position_id",
			"has_reconciled_entries", "hide_post_button", "highest_name",
			"id", "inalterable_hash", "incoterm_location",
			"invoice_currency_rate", "invoice_date", "invoice_date_due",
			"invoice_filter_type_domain", "invoice_has_outstanding", "invoice_incoterm_id",
			"invoice_line_ids", "invoice_origin", "invoice_outstanding_credits_debits_widget",
			"invoice_payment_term_id", "invoice_payments_widget", "invoice_pdf_report_id",
			"invoice_source_email", "invoice_user_id", "invoice_vendor_bill_id",
			"is_being_sent", "is_move_sent", "journal_id",
			"move_type", "name", "name_placeholder",
			"narration", "need_cancel_request", "origin_payment_id",
			"partner_bank_id", "partner_credit_warning", "partner_id",
			"payment_count", "payment_reference", "payment_state",
			"posted_before", "preferred_payment_method_line_id", "qr_code_method",
			"quick_edit_mode", "quick_edit_total_amount", "quick_encoding_vals",
			"ref", "restrict_mode_hash_table", "reversed_entry_id",
			"sale_order_count", "show_delivery_date", "show_name_warning",
			"show_reset_to_draft_button", "show_update_fpos", "state",
			"statement_id", "statement_line_id", "suitable_journal_ids",
			"tax_calculation_rounding_method", "tax_cash_basis_created_move_ids", "tax_cash_basis_origin_move_id",
			"tax_country_id", "tax_lock_date_message", "tax_totals",
			"team_id", "transaction_count", "user_id",
		},
		registeredHidden: []string{
			"company_id", "invoice_origin", "journal_id",
			"move_type", "payment_state", "show_delivery_date", "state",
		},
		godo: []string{
			"amount_residual", "amount_total", "company_id",
			"date", "delivery_date", "incoterm_location", "invoice_date", "invoice_incoterm_id",
			"journal_id", "line_ids", "name", "partner_id",
			"ref", "state",
		},
		referenceOnly: []string{
			"abnormal_amount_warning", "abnormal_date_warning", "authorized_transaction_ids",
			"auto_post", "auto_post_until", "bank_partner_id",
			"checked", "commercial_partner_id", "company_currency_id",
			"company_price_include", "country_code", "currency_id",
			"display_inactive_currency_warning", "display_qr_code",
			"duplicated_ref_ids", "expected_currency_rate", "fiscal_position_id",
			"has_reconciled_entries", "hide_post_button", "highest_name",
			"id", "inalterable_hash",
			"invoice_currency_rate", "invoice_date_due", "invoice_filter_type_domain",
			"invoice_has_outstanding", "invoice_line_ids",
			"invoice_origin", "invoice_outstanding_credits_debits_widget", "invoice_payment_term_id",
			"invoice_payments_widget", "invoice_pdf_report_id", "invoice_source_email",
			"invoice_user_id", "invoice_vendor_bill_id", "is_being_sent",
			"is_move_sent", "move_type", "name_placeholder",
			"narration", "need_cancel_request", "origin_payment_id",
			"partner_bank_id", "partner_credit_warning", "payment_count",
			"payment_reference", "payment_state", "posted_before",
			"preferred_payment_method_line_id", "qr_code_method", "quick_edit_mode",
			"quick_edit_total_amount", "quick_encoding_vals", "restrict_mode_hash_table",
			"reversed_entry_id", "sale_order_count", "show_delivery_date",
			"show_name_warning", "show_reset_to_draft_button", "show_update_fpos",
			"statement_id", "statement_line_id", "suitable_journal_ids",
			"tax_calculation_rounding_method", "tax_cash_basis_created_move_ids", "tax_cash_basis_origin_move_id",
			"tax_country_id", "tax_lock_date_message", "tax_totals",
			"team_id", "transaction_count", "user_id",
		},
		godoOnly: []string{"amount_total", "line_ids"},
	},

	{
		model:    view001ResUsersModel,
		viewType: "list",
		reference: []string{
			"lang", "login", "login_date", "name", "state",
		},
		registeredHidden: []string{},
		godo: []string{
			"active", "create_date", "email", "is_superuser", "lang", "login",
			"name", "write_date",
		},
		referenceOnly: []string{"login_date", "state"},
		godoOnly: []string{
			"active", "create_date", "email", "is_superuser", "write_date",
		},
		defaultVisible: []string{
			"name", "login", "lang",
		},
	},

	{
		model:    view001ResUsersModel,
		viewType: "form",
		reference: []string{
			"email", "image_1920", "login", "mobile", "name", "phone",
		},
		registeredHidden: []string{"email"},
		godo: []string{
			"email", "login", "name",
		},
		referenceOnly: []string{"image_1920", "mobile", "phone"},
		godoOnly:      []string{},
	},

	{
		model:    view001ResUsersModel,
		viewType: "search",
		reference: []string{
			"name", "share",
		},
		registeredHidden: []string{},
		godo: []string{
			"name",
		},
		referenceOnly: []string{"share"},
		godoOnly:      []string{},
	},

	{
		model:    view001ResCompanyModel,
		viewType: "list",
		reference: []string{
			"active", "child_ids", "name", "partner_id", "sequence",
		},
		registeredHidden: []string{"active"},
		godo: []string{
			"active", "create_date", "currency_id", "email", "name", "phone",
			"website", "write_date",
		},
		referenceOnly: []string{"child_ids", "partner_id", "sequence"},
		godoOnly: []string{
			"create_date", "currency_id", "email", "phone", "website",
			"write_date",
		},
		defaultVisible: []string{"name"},
	},

	{
		model:    view001ResCompanyModel,
		viewType: "form",
		reference: []string{
			"account_enabled_tax_country_ids", "alias_domain_id", "all_child_ids",
			"child_ids", "city", "color", "company_registry",
			"company_registry_placeholder", "company_vat_placeholder",
			"country_id", "currency_id", "email", "iap_enrich_auto_done", "logo",
			"mobile", "name", "parent_id", "partner_gid", "phone", "state_id",
			"street", "street2", "vat", "website", "zip",
		},
		registeredHidden: []string{},
		godo: []string{
			"company_registry", "currency_id", "email", "logo", "name", "phone",
			"vat", "website",
		},
		referenceOnly: []string{
			"account_enabled_tax_country_ids", "alias_domain_id", "all_child_ids",
			"child_ids", "city", "color", "company_registry_placeholder",
			"company_vat_placeholder", "country_id", "iap_enrich_auto_done",
			"mobile", "parent_id", "partner_gid", "state_id", "street", "street2",
			"zip",
		},
		godoOnly: []string{},
	},

	{
		model:    view001ResCompanyModel,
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
		model:    view001ProjectProjectModel,
		viewType: "list",
		reference: []string{
			"active", "allow_billable", "allow_milestones", "company_id", "date",
			"date_start", "display_name", "is_favorite", "is_milestone_exceeded",
			"last_update_color", "last_update_status", "message_needaction",
			"name", "partner_id", "sale_line_id", "sequence", "tag_ids", "user_id",
		},
		registeredHidden: []string{
			"active", "company_id", "message_needaction", "name",
		},
		godo: []string{
			"active", "date_end", "date_start", "display_name", "name", "partner_id", "user_id",
		},
		referenceOnly: []string{
			"allow_billable", "allow_milestones", "company_id", "date", "is_favorite", "is_milestone_exceeded", "last_update_color", "last_update_status", "message_needaction", "sale_line_id", "sequence", "tag_ids",
		},
		godoOnly: []string{"date_end"},
		defaultVisible: []string{
			"display_name", "partner_id", "user_id",
		},
	},

	{
		model:    view001ProjectProjectModel,
		viewType: "form",
		reference: []string{
			"access_instruction_message", "active", "alias_contact",
			"alias_domain_id", "alias_email", "alias_id", "alias_name",
			"allow_billable", "closed_task_count", "company_id", "date",
			"date_start", "description", "display_sales_stat_buttons",
			"has_any_so_to_invoice", "has_any_so_with_nothing_to_invoice",
			"is_favorite", "label_tasks", "last_update_color",
			"last_update_status", "name", "partner_id", "privacy_visibility",
			"privacy_visibility_warning", "reinvoiced_sale_order_id",
			"sale_line_id", "sale_order_count", "sale_order_state", "tag_ids",
			"task_completion_percentage", "task_count", "update_count", "user_id",
		},
		registeredHidden: []string{
			"active", "company_id", "privacy_visibility",
		},
		godo: []string{
			"active", "company_id", "date_end", "date_start", "description",
			"name", "partner_id", "user_id",
		},
		referenceOnly: []string{
			"access_instruction_message", "alias_contact", "alias_domain_id",
			"alias_email", "alias_id", "alias_name", "allow_billable",
			"closed_task_count", "date", "display_sales_stat_buttons",
			"has_any_so_to_invoice", "has_any_so_with_nothing_to_invoice",
			"is_favorite", "label_tasks", "last_update_color",
			"last_update_status", "privacy_visibility",
			"privacy_visibility_warning", "reinvoiced_sale_order_id",
			"sale_line_id", "sale_order_count", "sale_order_state", "tag_ids",
			"task_completion_percentage", "task_count", "update_count",
		},
		godoOnly: []string{"date_end"},
	},

	{
		model:    view001ProjectProjectModel,
		viewType: "search",
		reference: []string{
			"name", "partner_id", "sale_order_id", "tag_ids", "user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "partner_id", "user_id",
		},
		referenceOnly: []string{"sale_order_id", "tag_ids"},
		godoOnly:      []string{},
	},
}

// TestDifferentialViewArchAccountUsersCompanyProject extends the res.partner,
// sale.order/product.product and crm/project/stock arches to account.move,
// res.users, res.company and project.project.
func TestDifferentialViewArchAccountUsersCompanyProject(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing account.move, res.users, res.company and project.project list/form/search arches against the pinned reference", view001Capability)

	view001RunArchPins(t, h,
		[]string{view001AccountMoveModel, view001ResUsersModel, view001ResCompanyModel, view001ProjectProjectModel},
		view001AccountUsersCompanyProjectArches)

	view001AccountMoveFormConditionPin(t, h)
}

// The account.move form pin above records which fields godo and the reference
// declare, but not the modifier that gates each one. Part 2 re-added
// invoice_date and amount_residual with the reference's own conditions, so this
// fixture pins the served invisible expression for both against the expression
// the reference arch carries.
var view001AccountMoveFormConditions = map[string]string{
	"invoice_date":    "move_type not in ('out_invoice', 'out_refund', 'out_receipt')",
	"amount_residual": "state == 'draft'",
}

func view001AccountMoveFormConditionPin(t *testing.T, h *diffHarness) {
	t.Helper()

	arch := view001ReferenceArch(t, h, view001AccountMoveModel, "form")
	for name, want := range view001AccountMoveFormConditions {
		if got := view001ArchInvisible(arch, name); got != want {
			t.Fatalf("reference account.move form %s invisible = %q, want %q", name, got, want)
		}
	}

	var response struct {
		Fields []struct {
			Name      string `json:"name"`
			Invisible string `json:"invisible"`
		} `json:"fields"`
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodGet, "/api/v1/views/account.move/form", nil, &response); err != nil {
		t.Fatalf("godo account.move/form view endpoint failed: %v", err)
	}
	got := map[string]string{}
	for _, field := range response.Fields {
		got[field.Name] = field.Invisible
	}
	for name, want := range view001AccountMoveFormConditions {
		if got[name] != want {
			t.Errorf("godo account.move form %s invisible = %q, want %q", name, got[name], want)
		}
	}
}

// view001ArchInvisible returns the invisible attribute of the first field named
// name in an arch, or "" when the field declares no invisible modifier.
func view001ArchInvisible(arch, name string) string {
	marker := `name="` + name + `"`
	for _, chunk := range strings.Split(arch, "<field ") {
		if !strings.Contains(chunk, marker) {
			continue
		}
		end := strings.Index(chunk, ">")
		if end < 0 {
			continue
		}
		tag := chunk[:end]
		i := strings.Index(tag, `invisible="`)
		if i < 0 {
			return ""
		}
		rest := tag[i+len(`invisible="`):]
		if j := strings.Index(rest, `"`); j >= 0 {
			return rest[:j]
		}
		return ""
	}
	return ""
}
