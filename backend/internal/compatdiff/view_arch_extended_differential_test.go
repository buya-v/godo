package compatdiff

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
)

// VIEW-001 extension: the same differential arch comparison the res.partner
// fixture applies is extended to sale.order and product.product, and VIEW-003
// adds their kanban/calendar/graph/pivot arches. For each model/view the arch
// is fetched from the pinned Odoo 18 reference with get_views and from godo's
// GET /api/v1/views/<model>/<type>.
//
// The fixture pins, per view:
//   - the reference's top-level declared field set (children of an x2many field
//     belong to the relation's model and are not part of this view's set);
//   - which of those fields the reference arch statically hides
//     (invisible="1"/column_invisible="1"), restricted to fields godo registers;
//   - godo's exact served field set;
//   - the recorded differences in both directions.
//
// It then asserts the two contracts VIEW-001 owns: every godo arch field exists
// in godo's fields_get registry, and every field the reference shows that godo
// registers and does not statically hide is shown by godo. Fields the reference
// shows but godo does not register (mobile, tag_ids, qty_available, ...) are
// recorded as reference-only and are REF-001/other-capability work, not a
// VIEW-001 gap; fields godo registers but the reference does not declare are
// recorded as godo-only extensions.
//
// Nothing is created on either side, so there is nothing to clean up in the
// shared reference database. The godo URL defaults to http://localhost:8081 in
// setupAppsRecordAPIHarness like every other differential suite; run it against
// the isolated dev server with GODO_URL=http://localhost:8082.

const (
	view001SaleOrderModel = "sale.order"
	view001ProductModel   = "product.product"
)

// view001ArchPin pins one model/view arch comparison: the reference's declared
// top-level field set, the registered subset of it the reference still hides,
// godo's exact served set, the recorded differences in both directions, and —
// for list views — the reference's default-visible columns restricted to the
// fields godo registers. The list columns are compared in arch order, because
// the order is part of the rendered view.
type view001ArchPin struct {
	model            string
	viewType         string
	reference        []string
	registeredHidden []string
	// registeredUnrendered records registered reference fields that the
	// reference arch declares and does not statically hide, but godo's served
	// arch does not render. It is a recorded divergence, not a weakened gap
	// assertion: every entry is named here and logged when skipped, so a field
	// can only be exempted by an explicit pin, never silently.
	registeredUnrendered []string
	godo                 []string
	referenceOnly        []string
	godoOnly             []string
	defaultVisible       []string
	// defaultVisibleRenames maps a reference list field to the godo field that
	// carries it under a REF-001 generation rename, so the renamed column keeps
	// the reference column's default visibility.
	defaultVisibleRenames map[string]string
	// referenceModel overrides the model name used for the reference get_views
	// call when godo's model is a REF-001 generation rename of the reference's.
	// project.task.stage is project.task.type on the reference. Empty means the
	// pin's own model.
	referenceModel string
	// godoAbsent records that godo serves no view of this type at all: the
	// model has no ir_ui_view row of the type and GET
	// /api/v1/views/<model>/<type> answers 404. The reference's declared set is
	// still pinned and recorded as reference-only; no view is created on godo.
	godoAbsent bool
}

// Reference sets captured from the pinned Odoo 18 reference (godo_ref_apps) via
// get_views. reference is the sorted top-level declared set; registeredHidden is
// the subset of it that godo registers and the arch statically hides, so the
// gap assertion must not demand it.
var view001ExtendedArches = []view001ArchPin{

	{
		model:    "sale.order",
		viewType: "list",
		reference: []string{
			"activity_ids", "amount_tax", "amount_total", "amount_untaxed",
			"client_order_ref", "commitment_date", "company_id", "currency_id",
			"date_order", "delivery_status", "effective_date", "expected_date",
			"invoice_status", "message_needaction", "name", "partner_id",
			"state", "tag_ids", "team_id", "user_id", "validity_date",
		},
		registeredHidden: []string{
			"company_id", "effective_date", "message_needaction",
		},
		godo: []string{
			"amount_tax", "amount_total", "amount_untaxed", "date_order",
			"name", "partner_id", "state", "user_id", "validity_date",
		},
		referenceOnly: []string{
			"activity_ids", "client_order_ref", "commitment_date", "company_id",
			"currency_id", "delivery_status", "effective_date", "expected_date",
			"invoice_status", "message_needaction", "tag_ids", "team_id",
		},
		godoOnly: []string{},
		defaultVisible: []string{
			"name", "date_order", "partner_id", "user_id", "amount_total",
		},
	},

	{
		model:    "sale.order",
		viewType: "form",
		reference: []string{
			"authorized_transaction_ids", "campaign_id", "client_order_ref",
			"closed_task_count", "commitment_date", "company_id",
			"company_price_include", "completed_task_percentage",
			"country_code", "currency_id", "customizable_pdf_form_fields",
			"date_order", "delivery_count", "delivery_status",
			"duplicated_order_ids", "effective_date", "expected_date",
			"fiscal_position_id", "has_active_pricelist",
			"has_archived_products", "incoterm", "incoterm_location",
			"invoice_count", "invoice_status", "is_pdf_quote_builder_available",
			"is_product_milestone", "json_popover", "locked", "medium_id",
			"name", "note", "opportunity_id", "order_line", "origin",
			"partner_credit_warning", "partner_id", "partner_invoice_id",
			"payment_term_id", "picking_policy", "prepayment_percent",
			"pricelist_id", "project_count", "project_id", "project_ids",
			"quotation_document_ids", "reference", "require_payment",
			"require_signature", "sale_order_option_ids",
			"show_create_project_button", "show_json_popover",
			"show_project_button", "show_task_button", "show_update_fpos",
			"show_update_pricelist", "source_id", "state", "tag_ids",
			"tasks_count", "tax_calculation_rounding_method", "tax_country_id",
			"tax_totals", "team_id", "user_id", "validity_date", "warehouse_id",
		},
		registeredHidden: []string{
			// locked is now a registered sale.order field; the reference's form
			// arch pins it invisible, so record it as registered-hidden rather
			// than demand godo's arch render it.
			"company_id", "locked",
		},
		registeredUnrendered: []string{
			// APP-ACC-001s registers sale.order.delivery_count as a non-stored
			// compute, so godo now knows the field the reference's form shows as
			// the "Delivery Orders" stat. godo's form arch still does not render
			// it; that UI gap is recorded here rather than covered by adding a
			// view field (which would need a view data update and migration this
			// field-only slice does not have).
			"delivery_count",
		},
		godo: []string{
			"amount_tax", "amount_total", "amount_untaxed", "company_id",
			"date_order", "effective_date", "incoterm", "incoterm_location",
			"name", "note", "opportunity_id", "order_line", "origin",
			"partner_id", "state", "user_id", "validity_date",
		},
		referenceOnly: []string{
			"authorized_transaction_ids", "campaign_id", "client_order_ref",
			"closed_task_count", "commitment_date", "company_price_include",
			"completed_task_percentage", "country_code", "currency_id",
			"customizable_pdf_form_fields", "delivery_count", "delivery_status",
			"duplicated_order_ids", "expected_date",
			"fiscal_position_id", "has_active_pricelist",
			"has_archived_products",
			"invoice_count", "invoice_status", "is_pdf_quote_builder_available",
			"is_product_milestone", "json_popover", "locked", "medium_id",
			"partner_credit_warning", "partner_invoice_id", "payment_term_id",
			"picking_policy", "prepayment_percent", "pricelist_id",
			"project_count", "project_id", "project_ids",
			"quotation_document_ids", "reference", "require_payment",
			"require_signature", "sale_order_option_ids",
			"show_create_project_button", "show_json_popover",
			"show_project_button", "show_task_button", "show_update_fpos",
			"show_update_pricelist", "source_id", "tag_ids", "tasks_count",
			"tax_calculation_rounding_method", "tax_country_id", "tax_totals",
			"team_id", "warehouse_id",
		},
		godoOnly: []string{
			"amount_tax", "amount_total", "amount_untaxed",
		},
	},

	{
		model:    "sale.order",
		viewType: "search",
		reference: []string{
			"name", "order_line", "partner_id", "project_id", "team_id",
			"user_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"name", "order_line", "partner_id", "user_id",
		},
		referenceOnly: []string{
			"project_id", "team_id",
		},
		godoOnly: []string{},
	},

	// VIEW-003: the reference defines a calendar, graph and pivot arch for
	// sale.order; godo now defines them in modules/sales/data/views.xml from
	// the registered subset of the reference fields. The calendar's date field
	// is godo's registered date_order; the reference's activity_date_deadline
	// belongs to the mail module, which godo does not have (recorded
	// divergence). activity_ids, currency_id and payment_term_id are reference
	// fields godo does not register.
	{
		model:    "sale.order",
		viewType: "calendar",
		reference: []string{
			"activity_ids", "amount_total", "currency_id", "partner_id",
			"payment_term_id", "state",
		},
		registeredHidden: []string{
			"state",
		},
		godo: []string{
			"amount_total", "partner_id", "state",
		},
		referenceOnly: []string{
			"activity_ids", "currency_id", "payment_term_id",
		},
		godoOnly: []string{},
	},

	{
		model:    "sale.order",
		viewType: "graph",
		reference: []string{
			"amount_total", "partner_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"amount_total", "partner_id",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},

	{
		model:    "sale.order",
		viewType: "pivot",
		reference: []string{
			"amount_total", "date_order",
		},
		registeredHidden: []string{},
		godo: []string{
			"amount_total", "date_order",
		},
		referenceOnly: []string{},
		godoOnly:      []string{},
	},

	{
		model:    "product.product",
		viewType: "list",
		reference: []string{
			"active", "additional_product_tag_ids", "barcode", "categ_id",
			"default_code", "is_favorite", "is_storable", "lst_price", "name",
			"product_tag_ids", "product_tmpl_id", "qty_available",
			"standard_price", "type", "virtual_available",
		},
		registeredHidden: []string{
			"active", "is_storable",
		},
		godo: []string{
			"active", "barcode", "categ_id", "default_code", "list_price",
			"name", "standard_price", "type", "uom_id",
		},
		referenceOnly: []string{
			"additional_product_tag_ids", "is_favorite", "is_storable",
			"lst_price", "product_tag_ids", "product_tmpl_id", "qty_available",
			"virtual_available",
		},
		godoOnly: []string{
			"list_price", "uom_id",
		},
		defaultVisible: []string{
			"default_code", "name", "list_price", "standard_price",
		},
		defaultVisibleRenames: map[string]string{"lst_price": "list_price"},
	},

	{
		model:    "product.product",
		viewType: "form",
		reference: []string{
			"active", "additional_product_tag_ids", "attribute_line_ids",
			"barcode", "categ_id", "combo_ids", "company_id",
			"cost_currency_id", "currency_id", "default_code", "description",
			"description_pickingin", "description_pickingout",
			"description_sale", "expense_policy", "fiscal_country_codes",
			"has_available_route_ids", "id", "image_1920", "invoice_policy",
			"is_favorite", "is_product_variant", "is_storable", "list_price",
			"lot_valuated", "lst_price", "name", "nbr_moves_in",
			"nbr_moves_out", "nbr_reordering_rules", "optional_product_ids",
			"product_document_count", "product_tag_ids", "product_tmpl_id",
			"product_tooltip", "product_variant_count", "product_variant_id",
			"project_id", "project_template_id", "purchase_ok", "qty_available",
			"reordering_max_qty", "reordering_min_qty", "route_from_categ_ids",
			"route_ids", "sale_delay", "sale_ok", "sales_count",
			"service_policy", "service_tracking", "service_type",
			"show_forecasted_qty_status_button",
			"show_on_hand_qty_status_button", "standard_price",
			"supplier_taxes_id", "tax_string", "taxes_id", "tracking", "type",
			"virtual_available", "visible_expense_policy", "volume",
			"volume_uom_name", "weight", "weight_uom_name",
		},
		registeredHidden: []string{
			"active", "id", "list_price",
		},
		godo: []string{
			"active", "barcode", "categ_id", "default_code", "description",
			"description_sale", "is_storable", "list_price", "name",
			"purchase_ok", "sale_ok", "standard_price", "type", "uom_id",
		},
		referenceOnly: []string{
			"additional_product_tag_ids", "attribute_line_ids", "combo_ids",
			"company_id", "cost_currency_id", "currency_id",
			"description_pickingin", "description_pickingout", "expense_policy",
			"fiscal_country_codes", "has_available_route_ids", "id",
			"image_1920", "invoice_policy", "is_favorite", "is_product_variant",
			"lot_valuated", "lst_price", "nbr_moves_in", "nbr_moves_out",
			"nbr_reordering_rules", "optional_product_ids",
			"product_document_count", "product_tag_ids", "product_tmpl_id",
			"product_tooltip", "product_variant_count", "product_variant_id",
			"project_id", "project_template_id", "qty_available",
			"reordering_max_qty", "reordering_min_qty", "route_from_categ_ids",
			"route_ids", "sale_delay", "sales_count", "service_policy",
			"service_tracking", "service_type",
			"show_forecasted_qty_status_button",
			"show_on_hand_qty_status_button", "supplier_taxes_id", "tax_string",
			"taxes_id", "tracking", "virtual_available",
			"visible_expense_policy", "volume", "volume_uom_name", "weight",
			"weight_uom_name",
		},
		godoOnly: []string{
			"uom_id",
		},
	},

	{
		model:    "product.product",
		viewType: "search",
		reference: []string{
			"all_product_tag_ids", "categ_id", "location_id", "name",
			"product_tmpl_id", "warehouse_id",
		},
		registeredHidden: []string{},
		godo: []string{
			"categ_id", "name",
		},
		referenceOnly: []string{
			"all_product_tag_ids", "location_id", "product_tmpl_id",
			"warehouse_id",
		},
		godoOnly: []string{},
	},

	// VIEW-003: the reference defines a kanban arch for product.product; godo
	// now defines one from the registered subset of the reference's card
	// fields. activity_state, color, image_128, is_favorite and lst_price are
	// reference fields godo does not register (activity_state is mail-backed;
	// the rest are the reference's image/favourite/price-list generation
	// names); godo serves its registered list_price instead of lst_price.
	{
		model:    "product.product",
		viewType: "kanban",
		reference: []string{
			"activity_state", "color", "default_code", "image_128",
			"is_favorite", "lst_price", "name",
		},
		registeredHidden: []string{},
		godo: []string{
			"default_code", "list_price", "name",
		},
		referenceOnly: []string{
			"activity_state", "color", "image_128", "is_favorite", "lst_price",
		},
		godoOnly: []string{
			"list_price",
		},
	},
}

// TestDifferentialViewArchSaleOrderAndProduct extends the res.partner arch
// fixture to sale.order and product.product: list, form and search are fetched
// live from both sides, each side's field set is pinned, the recorded
// differences are pinned, and the registered-reference visible fields must all
// be present in godo's arch.
func TestDifferentialViewArchSaleOrderAndProduct(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	t.Logf("%s: comparing sale.order and product.product list/form/search arches against the pinned reference", view001Capability)
	t.Logf("VIEW-003: comparing the sale.order calendar/graph/pivot and product.product kanban arches against the pinned reference")

	view001RunArchPins(t, h, []string{view001SaleOrderModel, view001ProductModel}, view001ExtendedArches)
}

// view001RunArchPins runs the differential arch comparison for each pin,
// asserting per view that the reference's declared set matches its pin, that
// the registered-hidden subset matches, that godo's served set matches its pin,
// that the recorded differences hold in both directions, that every godo arch
// field exists in godo's fields_get registry, and that every reference field
// godo registers and does not statically hide is shown by godo. It is shared by
// the sale.order/product.product and crm/project/stock fixtures.
func view001RunArchPins(t *testing.T, h *diffHarness, models []string, pins []view001ArchPin) {
	t.Helper()

	registries := map[string]map[string]bool{}
	for _, model := range models {
		registries[model] = view001RegistryFieldNames(t, h, model)
		if len(registries[model]) == 0 {
			t.Fatalf("godo fields_get returned no %s fields", model)
		}
	}

	for _, pin := range pins {
		t.Run(pin.model+"/"+pin.viewType, func(t *testing.T) {
			registry := registries[pin.model]
			referenceModel := pin.model
			if pin.referenceModel != "" {
				referenceModel = pin.referenceModel
			}

			arch := view001ReferenceArch(t, h, referenceModel, pin.viewType)
			declared, hidden := view001ArchFieldSet(t, arch)
			if diff := view001DiffSorted(declared, pin.reference); len(diff) != 0 {
				t.Fatalf("reference %s %s arch fields drift from the pinned Odoo 18 reference: %v", referenceModel, pin.viewType, diff)
			}
			if got := view001RegisteredNames(hidden, registry); !view001Equal(got, pin.registeredHidden) {
				t.Errorf("%s %s reference registered-hidden fields = %v, want %v", pin.model, pin.viewType, got, pin.registeredHidden)
			}

			var godoFields []string
			if pin.godoAbsent {
				view001AssertGodoViewAbsent(t, h, pin.model, pin.viewType)
			} else {
				godoFields = view001GodoArchFields(t, h, pin.model, pin.viewType)
				if diff := view001DiffSorted(godoFields, pin.godo); len(diff) != 0 {
					t.Fatalf("godo %s %s arch fields changed: %v", pin.model, pin.viewType, diff)
				}

				// A list's columns are only equivalent if the same fields show by
				// default, in the same order. Comparing field names alone let a
				// list pass while godo showed columns the reference hides by
				// default (a0d10ed, 79849ab).
				if pin.viewType == "list" {
					if got := view001ReferenceDefaultVisibleRenamed(t, arch, registry, pin.defaultVisibleRenames); !view001Equal(got, pin.defaultVisible) {
						t.Errorf("%s list reference default-visible columns = %v, want %v", pin.model, got, pin.defaultVisible)
					}
					if got := view001GodoDefaultVisible(t, h, pin.model, registry); !view001Equal(got, pin.defaultVisible) {
						t.Errorf("%s list godo default-visible columns = %v, want reference %v", pin.model, got, pin.defaultVisible)
					}
				}
			}

			if got := view001SortedDiff(declared, godoFields); !view001Equal(got, pin.referenceOnly) {
				t.Errorf("%s %s reference-only fields = %v, want %v", pin.model, pin.viewType, got, pin.referenceOnly)
			}
			if got := view001SortedDiff(godoFields, declared); !view001Equal(got, pin.godoOnly) {
				t.Errorf("%s %s godo-only fields = %v, want %v", pin.model, pin.viewType, got, pin.godoOnly)
			}

			// Every field godo's arch names must exist in its registry,
			// otherwise the view silently renders a dangling name.
			for _, name := range godoFields {
				if _, ok := registry[name]; !ok {
					t.Errorf("godo %s %s arch names unregistered field %q", pin.model, pin.viewType, name)
				}
			}

			// Conversely, any field the reference shows that godo registers and
			// does not statically hide must be shown by godo. This is the gap
			// VIEW-001 closes for these models. It does not apply to a view type
			// godo does not serve: that absence is recorded, not filled.
			if pin.godoAbsent {
				return
			}
			hiddenRegistered := make(map[string]bool, len(pin.registeredHidden))
			for _, name := range pin.registeredHidden {
				hiddenRegistered[name] = true
			}
			unrenderedRegistered := make(map[string]bool, len(pin.registeredUnrendered))
			for _, name := range pin.registeredUnrendered {
				unrenderedRegistered[name] = true
				// A recorded divergence must be real: the field has to be
				// registered by godo, genuinely shown by the reference and
				// genuinely absent from godo's arch. Refuse to let the pin
				// excuse a field godo already renders or the reference hides.
				if _, ok := registry[name]; !ok {
					t.Errorf("%s %s pin records %q as unrendered but godo does not register it", pin.model, pin.viewType, name)
					continue
				}
				if hidden[name] {
					t.Errorf("%s %s pin records %q as unrendered but the reference statically hides it; use registeredHidden", pin.model, pin.viewType, name)
					continue
				}
				if view001Contains(godoFields, name) {
					t.Errorf("%s %s pin records %q as unrendered but godo's arch renders it", pin.model, pin.viewType, name)
				}
			}
			for _, name := range declared {
				if _, ok := registry[name]; !ok {
					continue
				}
				if hiddenRegistered[name] {
					continue
				}
				if unrenderedRegistered[name] {
					t.Logf("%s %s recorded divergence: reference shows registered field %q, godo registers but does not render it", pin.model, pin.viewType, name)
					continue
				}
				if !view001Contains(godoFields, name) {
					t.Errorf("godo %s %s arch omits registered reference field %q", pin.model, pin.viewType, name)
				}
			}
		})
	}
}

// view001AssertGodoViewAbsent asserts that godo serves no view of the given
// model/type. A pin records such an absence explicitly (godoAbsent) instead of
// creating a view godo never had; if the view is added deliberately later, the
// pin must be replaced with its field set.
func view001AssertGodoViewAbsent(t *testing.T, h *diffHarness, model, viewType string) {
	t.Helper()
	var response view001ViewResponse
	path := fmt.Sprintf("/api/v1/views/%s/%s", model, viewType)
	err := h.godo.ModelRequest(h.ctx, http.MethodGet, path, nil, &response)
	if err == nil {
		t.Fatalf("godo now serves %s (view %q) but this pin records no view of that type; "+
			"pin its field set instead", path, response.Name)
	}
	if !strings.Contains(err.Error(), "404") {
		t.Fatalf("godo %s failed with %v, want HTTP 404 (no view)", path, err)
	}
}

// view001ArchFieldSet parses an arch and returns the top-level declared field
// names sorted, plus the set of those names that any occurrence statically
// hides. Only fields whose enclosing x2many chain is empty count: a child of an
// order_line or attribute_line_ids editor belongs to the relation's model, not
// to this view's field set.
func view001ArchFieldSet(t *testing.T, arch string) ([]string, map[string]bool) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(arch))
	declared := map[string]bool{}
	hidden := map[string]bool{}
	var stack []string
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			local := element.Name.Local
			if view001EmbedsX2Many(parent, local) {
				depth++
			}
			if local == "field" && depth == 0 {
				name := ""
				for _, attr := range element.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
						break
					}
				}
				if name != "" {
					declared[name] = true
					for _, attr := range element.Attr {
						switch attr.Name.Local {
						case "invisible", "column_invisible":
							if view001Truthy(attr.Value) {
								hidden[name] = true
							}
						}
					}
				}
			}
			stack = append(stack, local)
		case xml.EndElement:
			local := element.Name.Local
			if len(stack) >= 2 && view001EmbedsX2Many(stack[len(stack)-2], local) {
				depth--
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	names := make([]string, 0, len(declared))
	for name := range declared {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, hidden
}

// view001ReferenceDefaultVisible returns the reference list's default-visible
// columns, in arch order, restricted to the fields godo registers. A column is
// default-visible when no occurrence of the field carries optional="hide" or a
// literal column_invisible="True"; a context-dependent column_invisible (for
// example column_invisible="context.get('default_project_id')") is treated as
// visible because Odoo resolves it per request. Fields inside an embedded
// x2many editor belong to the relation and are ignored. view001ArchFieldSet
// treats a field as statically hidden if any occurrence hides it, so the two
// helpers agree.
func view001ReferenceDefaultVisible(t *testing.T, arch string, registry map[string]bool) []string {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(arch))
	var order []string
	hidden := map[string]bool{}
	var stack []string
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		switch element := token.(type) {
		case xml.StartElement:
			parent := ""
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			local := element.Name.Local
			if view001EmbedsX2Many(parent, local) {
				depth++
			}
			if local == "field" && depth == 0 {
				name := ""
				for _, attr := range element.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
						break
					}
				}
				if name != "" {
					if !view001Contains(order, name) {
						order = append(order, name)
					}
					for _, attr := range element.Attr {
						switch attr.Name.Local {
						case "optional":
							if attr.Value == "hide" {
								hidden[name] = true
							}
						case "column_invisible":
							if view001Truthy(attr.Value) {
								hidden[name] = true
							}
						}
					}
				}
			}
			stack = append(stack, local)
		case xml.EndElement:
			local := element.Name.Local
			if len(stack) >= 2 && view001EmbedsX2Many(stack[len(stack)-2], local) {
				depth--
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	visible := make([]string, 0, len(order))
	for _, name := range order {
		if !hidden[name] && registry[name] {
			visible = append(visible, name)
		}
	}
	return visible
}

// view001ReferenceDefaultVisibleRenamed is view001ReferenceDefaultVisible with
// REF-001 generation renames applied: a reference field godo carries under
// another name (project.task user_ids as user_id, product.product lst_price as
// list_price) keeps its default visibility under godo's name. Without it the
// renamed field falls outside godo's registry, and hiding the counterpart
// column in godo would be demanded instead of caught.
func view001ReferenceDefaultVisibleRenamed(t *testing.T, arch string, registry map[string]bool, renames map[string]string) []string {
	t.Helper()
	if len(renames) == 0 {
		return view001ReferenceDefaultVisible(t, arch, registry)
	}
	widened := make(map[string]bool, len(registry)+len(renames))
	for name := range registry {
		widened[name] = true
	}
	for from := range renames {
		widened[from] = true
	}
	visible := view001ReferenceDefaultVisible(t, arch, widened)
	for i, name := range visible {
		if to, ok := renames[name]; ok {
			visible[i] = to
		}
	}
	return visible
}

// view001GodoDefaultVisible returns the columns godo's /api/v1/views endpoint
// marks visible for a list, in arch order, restricted to the fields godo
// registers. A list has no user column preferences in the differential harness,
// so the endpoint's visible flag is the view's default.
func view001GodoDefaultVisible(t *testing.T, h *diffHarness, model string, registry map[string]bool) []string {
	t.Helper()
	var visible []string
	for _, field := range view001GodoArch(t, h, model, "list").Fields {
		if field.Visible && registry[field.Name] {
			visible = append(visible, field.Name)
		}
	}
	return visible
}

// view001EmbedsX2Many reports whether parent/local opens the editor of an
// x2many field, which means the fields inside it belong to the relation.
func view001EmbedsX2Many(parent, local string) bool {
	if parent != "field" {
		return false
	}
	switch local {
	case "list", "tree", "form", "kanban":
		return true
	}
	return false
}

func view001Truthy(value string) bool {
	switch strings.ToLower(value) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// view001RegisteredNames returns, sorted, the members of names that model
// registers.
func view001RegisteredNames(names map[string]bool, registry map[string]bool) []string {
	out := make([]string, 0, len(names))
	for name := range names {
		if registry[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
