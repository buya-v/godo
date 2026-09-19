package models

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/jackc/pgx/v5/pgtype"
)

// singleEmailRE is Odoo's tools.single_email_re (odoo/tools/mail.py), the
// pattern res.users.on_change_login matches a typed login against before
// treating it as an email address.
var singleEmailRE = regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,63}$`)

// partnerDisplayName renders res.partner's display_name the way the reference's
// res.partner._get_complete_name does (odoo/addons/base/models/res_partner.py):
//
//	name = self.name or ''
//	if self.company_name or self.parent_id:
//	    if not name and self.type in ('invoice', 'delivery', 'other'):
//	        name = type label
//	    if not self.is_company:
//	        name = f"{self.commercial_company_name or self.parent_id.name}, {name}"
//	return name.strip()
//
// The reference invents no placeholder for a nameless partner, so an empty name
// yields "" (or "Acme," for a nameless contact under a company), while a
// nameless partner of a displayed address type is named after that type, e.g.
// "Acme, Invoice Address".
//
// prefix is the resolved commercial_company_name -- the nearest ancestor that
// is a company, falling back to company_name, then the direct parent's name --
// and hasPrefix records whether the reference's guard (company_name or
// parent_id) is met at all. A company never gets the prefix. The prefix is
// resolved from the database by partnerParentPrefix; keeping the formatting
// here pure makes it testable without a live connection.
func partnerDisplayName(record map[string]interface{}, prefix string, hasPrefix bool) string {
	name, _ := record["name"].(string)
	if !hasPrefix {
		return strings.TrimSpace(name)
	}
	if name == "" {
		name = partnerAddressTypeLabel(record)
	}
	if isCompany, _ := record["is_company"].(bool); isCompany {
		return strings.TrimSpace(name)
	}
	return strings.TrimSpace(prefix + ", " + name)
}

// partnerAddressTypeLabel returns the label _get_complete_name substitutes for
// a nameless partner whose type is one of the displayed addresses
// (res.partner._complete_name_displayed_types = invoice/delivery/other). A
// 'contact' -- or any other value, including NULL -- yields "" so the name
// stays empty and the prefix strip leaves the reference's "Company,".
func partnerAddressTypeLabel(record map[string]interface{}) string {
	switch addressType, _ := record["type"].(string); addressType {
	case "invoice":
		return "Invoice Address"
	case "delivery":
		return "Delivery Address"
	case "other":
		return "Other Address"
	}
	return ""
}

// partnerParentPrefix resolves the name res.partner._get_complete_name prefixes
// a contact's complete name with, plus whether the reference's guard
// (company_name or parent_id) is met at all. The reference prefixes a
// non-company with:
//
//	partner.commercial_company_name or partner.parent_id.name
//
// commercial_company_name is the name of the nearest ancestor that is a
// company, or the partner's own company_name when the chain has none. When
// neither is set the direct parent's name is used. The whole ancestor chain is
// walked because a contact's parent may itself only be a contact under a
// company, e.g. grandchild -> contact -> company renders "Company, Grandchild".
// A company never receives the prefix, but it still reports whether the guard
// is met so the caller can apply the address-type label. Returns ("", false)
// when neither company_name nor parent_id is set (or the parent chain does not
// resolve) so the caller falls back to the bare name.
func partnerParentPrefix(ctx context.Context, dbPool *db.Pool, record map[string]interface{}) (string, bool) {
	companyName, _ := record["company_name"].(string)
	parentID := relationID(record["parent_id"])
	if isCompany, _ := record["is_company"].(bool); isCompany {
		// A company is never prefixed; it only needs the guard for the label.
		return "", companyName != "" || parentID > 0
	}
	if parentID <= 0 {
		if companyName != "" {
			return companyName, true
		}
		return "", false
	}
	if dbPool == nil {
		return companyName, companyName != ""
	}

	// Walk up from the direct parent; the nearest is_company ancestor is the
	// commercial company. The depth guard bounds a malformed parent cycle.
	const sql = `WITH RECURSIVE ancestors AS (
		SELECT name, is_company, parent_id, 1 AS depth FROM res_partner WHERE id = $1
		UNION ALL
		SELECT p.name, p.is_company, p.parent_id, a.depth + 1
		FROM res_partner p JOIN ancestors a ON p.id = a.parent_id
		WHERE a.depth < 32
	)
	SELECT name, is_company FROM ancestors ORDER BY depth`
	rows, err := dbPool.Query(ctx, sql, parentID)
	if err != nil {
		return companyName, companyName != ""
	}
	defer rows.Close()

	directParent := ""
	companyAncestor := ""
	found := false
	for rows.Next() {
		var name *string
		var isCompany *bool
		if err := rows.Scan(&name, &isCompany); err != nil {
			return companyName, companyName != ""
		}
		current := ""
		if name != nil {
			current = *name
		}
		if !found {
			directParent = current
			found = true
		}
		if companyAncestor == "" && isCompany != nil && *isCompany {
			companyAncestor = current
		}
	}
	if !found {
		// parent_id points at a row that does not exist: fall back to
		// company_name, else no prefix to add.
		if companyName != "" {
			return companyName, true
		}
		return "", false
	}
	if companyAncestor != "" {
		return companyAncestor, true
	}
	if companyName != "" {
		return companyName, true
	}
	return directParent, true
}

// partnerPrefix is the resolved prefix for one partner plus whether the
// reference's guard (company_name or parent_id) is met; it is
// partnerParentPrefix's two return values grouped so a whole Read's worth can
// travel through a context.
type partnerPrefix struct {
	prefix    string
	hasPrefix bool
}

// partnerPrefixCtxKey keys the read-wide prefix map that Read's prepare hook
// installs. The per-record display_name compute looks a record up in it instead
// of walking the parent chain itself.
type partnerPrefixCtxKey struct{}

func withPartnerPrefixes(ctx context.Context, prefixes map[int64]partnerPrefix) context.Context {
	return context.WithValue(ctx, partnerPrefixCtxKey{}, prefixes)
}

// partnerPrefixFromContext returns the batched prefix for a record when the
// current Read prepared one. A missing key means the compute was invoked
// outside Read (onchange, a direct compute call) and must fall back to its own
// query.
func partnerPrefixFromContext(ctx context.Context, recordID int64) (partnerPrefix, bool) {
	if ctx == nil {
		return partnerPrefix{}, false
	}
	prefixes, ok := ctx.Value(partnerPrefixCtxKey{}).(map[int64]partnerPrefix)
	if !ok {
		return partnerPrefix{}, false
	}
	prefix, ok := prefixes[recordID]
	return prefix, ok
}

// batchedPartnerPrefixes resolves partnerParentPrefix for every record of one
// Read in a single recursive query, keyed by the starting record id. For each
// record the chain CTE walks from its direct parent to the top (depth-bounded
// against a malformed cycle); the prefix is the nearest is_company ancestor's
// name, falling back to the record's own company_name and then the direct
// parent's name. An entry with hasPrefix=false means neither company_name nor
// parent_id is set (or the record is a company, which never carries the
// prefix), matching the single-record resolver exactly. Records that need no
// chain walk are answered without a query.
func batchedPartnerPrefixes(ctx context.Context, dbPool *db.Pool, records []map[string]interface{}) map[int64]partnerPrefix {
	prefixes := make(map[int64]partnerPrefix, len(records))
	startIDs := make([]int64, 0, len(records))
	ownCompanyName := make(map[int64]string, len(records))
	for _, record := range records {
		recordID := relationID(record["id"])
		if recordID <= 0 {
			continue
		}
		companyName, _ := record["company_name"].(string)
		parentID := relationID(record["parent_id"])
		if isCompany, _ := record["is_company"].(bool); isCompany {
			// A company never carries the prefix; only the guard matters.
			prefixes[recordID] = partnerPrefix{hasPrefix: companyName != "" || parentID > 0}
			continue
		}
		if parentID <= 0 {
			if companyName != "" {
				prefixes[recordID] = partnerPrefix{prefix: companyName, hasPrefix: true}
			} else {
				prefixes[recordID] = partnerPrefix{}
			}
			continue
		}
		startIDs = append(startIDs, recordID)
		ownCompanyName[recordID] = companyName
	}
	if dbPool == nil || len(startIDs) == 0 {
		return prefixes
	}

	// The seed row is each starting record's direct parent, and the recursive
	// term climbs the parent_id chain from there. Joining the CTE back to
	// res_partner emits one row per ancestor with its depth, so the first row
	// per root is the direct parent and the first is_company row is the nearest
	// company ancestor.
	const sql = `WITH RECURSIVE chain AS (
		SELECT r.id AS root_id, r.parent_id AS ancestor_id, 1 AS depth
		FROM res_partner r WHERE r.id = ANY($1)
		UNION ALL
		SELECT c.root_id, p.parent_id, c.depth + 1
		FROM res_partner p JOIN chain c ON p.id = c.ancestor_id
		WHERE c.depth < 32
	)
	SELECT c.root_id, p.name, p.is_company
	FROM chain c JOIN res_partner p ON p.id = c.ancestor_id
	ORDER BY c.root_id, c.depth`
	rows, err := dbPool.Query(ctx, sql, startIDs)
	if err != nil {
		return prefixes
	}
	defer rows.Close()

	directParent := make(map[int64]string, len(startIDs))
	companyAncestor := make(map[int64]string, len(startIDs))
	for rows.Next() {
		var rootID int64
		var name *string
		var isCompany *bool
		if err := rows.Scan(&rootID, &name, &isCompany); err != nil {
			return prefixes
		}
		current := ""
		if name != nil {
			current = *name
		}
		if _, seen := directParent[rootID]; !seen {
			directParent[rootID] = current
		}
		if _, seen := companyAncestor[rootID]; !seen && isCompany != nil && *isCompany {
			companyAncestor[rootID] = current
		}
	}
	for _, recordID := range startIDs {
		parent, found := directParent[recordID]
		if !found {
			// parent_id points at a row that does not exist: fall back to
			// company_name, else no prefix.
			if companyName := ownCompanyName[recordID]; companyName != "" {
				prefixes[recordID] = partnerPrefix{prefix: companyName, hasPrefix: true}
				continue
			}
			prefixes[recordID] = partnerPrefix{}
			continue
		}
		if name, ok := companyAncestor[recordID]; ok {
			prefixes[recordID] = partnerPrefix{prefix: name, hasPrefix: true}
			continue
		}
		if companyName := ownCompanyName[recordID]; companyName != "" {
			prefixes[recordID] = partnerPrefix{prefix: companyName, hasPrefix: true}
			continue
		}
		prefixes[recordID] = partnerPrefix{prefix: parent, hasPrefix: true}
	}
	return prefixes
}

// relationID reads the record id out of a many2one value. Reads yield the raw
// driver type (INTEGER columns surface as int32), in-flight onchange values
// arrive as JSON numbers (float64), and some callers pass the [id, label] pair.
func relationID(value interface{}) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case []interface{}:
		if len(v) > 0 {
			return relationID(v[0])
		}
	}
	return 0
}

// productDisplayName mirrors product.product._compute_display_name's fallback
// for a product with no matching supplier: get_display_name(name, default_code)
// (odoo/addons/product/models/product_product.py). It renders
// "[default_code] name" when a code is set and the name otherwise, collapsing
// to the empty string when both are empty. The reference invents no placeholder.
func productDisplayName(record map[string]interface{}) string {
	name, _ := record["name"].(string)
	defaultCode, _ := record["default_code"].(string)

	var parts []string
	if defaultCode != "" {
		parts = append(parts, fmt.Sprintf("[%s]", defaultCode))
	}
	if name != "" {
		parts = append(parts, name)
	}
	return strings.Join(parts, " ")
}

// RegisterComputedFields registers compute methods for computed fields
func RegisterComputedFields(dbPool *db.Pool, reg *registry.Registry) error {
	// Register dependencies for all computed fields in all models
	graph := computed.GetGraph()
	for _, modelName := range reg.List() {
		model, ok := reg.Get(modelName)
		if !ok {
			continue
		}

		for fieldName, field := range model.Fields() {
			if field.Compute() != "" && len(field.Depends()) > 0 {
				fullFieldName := fmt.Sprintf("%s.%s", model.Name(), fieldName)
				graph.AddDependency(fullFieldName, field.Depends())

				// Resolve related dependencies
				for _, dep := range field.Depends() {
					parts := strings.Split(dep, ".")
					if len(parts) > 1 {
						relFieldName := parts[0]
						targetFieldName := parts[1]

						relField, ok := model.Fields()[relFieldName]
						if ok && relField.Type() == "many2one" {
							targetModelName := relField.Relation()
							if targetModelName != "" {
								// When targetModelName.targetFieldName changes, update model.Name().fieldName by finding records via relFieldName
								graph.AddRelatedDependency(targetModelName, targetFieldName, model.Name(), relFieldName, fieldName)
							}
						}
					}
				}
			}
		}
	}

	// ir.actions.act_window.views is the reference's computed views list; it
	// does not depend on any other registration below, so register it first.
	if err := registerActWindowViewsCompute(reg, dbPool); err != nil {
		return err
	}

	// Register display_name for res.partner
	partnerModel, ok := reg.Get("res.partner")
	if !ok {
		return fmt.Errorf("res.partner model not found")
	}

	// Check if display_name field exists (it should have Compute set from loader)
	field, ok := partnerModel.Fields()["display_name"]
	if !ok {
		// Field doesn't exist - skip registration (might not be defined yet)
		return nil
	}

	// Register compute method. A Read prepares the whole id set at once (see
	// batchedPartnerPrefixes) and the per-record compute looks its prefix up;
	// outside a Read -- onchange, a direct compute call -- the context carries
	// no entry and it falls back to the single-record resolver.
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		if prepared, ok := partnerPrefixFromContext(ctx, recordID); ok {
			return partnerDisplayName(record, prepared.prefix, prepared.hasPrefix), nil
		}
		prefix, hasPrefix := partnerParentPrefix(ctx, poolFor(ctx, dbPool), record)
		return partnerDisplayName(record, prefix, hasPrefix), nil
	}

	// Register the compute method - this will also update the field metadata
	// Use the depends from the field definition if available, otherwise use ["name"]
	depends := field.Depends()
	if len(depends) == 0 {
		depends = []string{"name"}
	}

	err := computed.RegisterComputedField(partnerModel, "display_name", "_compute_display_name", depends, computeFunc)
	if err != nil {
		return fmt.Errorf("failed to register display_name compute: %w", err)
	}

	// Batch the parent-chain walk for a whole Read. Reading n partners
	// requesting display_name used to run n recursive CTEs; the prepare hook
	// resolves every prefix in one query and the compute above looks each
	// record up.
	computed.RegisterPrepare(partnerModel, "display_name", func(ctx context.Context, records []map[string]interface{}) (context.Context, error) {
		if dbPool == nil {
			return ctx, nil
		}
		prefixes := batchedPartnerPrefixes(ctx, poolFor(ctx, dbPool), records)
		if len(prefixes) == 0 {
			return ctx, nil
		}
		return withPartnerPrefixes(ctx, prefixes), nil
	})

	// complete_name is the stored form of the same string: the reference keeps
	// it as a column and searches display_name through it. Recompute supplies
	// the record read from the table (including is_company/parent_id), so the
	// same compute function works when it runs outside a Read.
	if field, ok := partnerModel.Fields()["complete_name"]; ok && field.Compute() != "" {
		depends := field.Depends()
		if len(depends) == 0 {
			depends = []string{"name", "parent_id"}
		}
		if err := computed.RegisterComputedField(partnerModel, "complete_name", "_compute_complete_name", depends, computeFunc); err != nil {
			return fmt.Errorf("failed to register complete_name compute: %w", err)
		}
	}

	// Register full_name computed field if it exists
	if field, ok := partnerModel.Fields()["full_name"]; ok && field.Compute() != "" {
		computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			// Build full name from name and email
			name, _ := record["name"].(string)
			email, _ := record["email"].(string)

			var parts []string
			if name != "" {
				parts = append(parts, name)
			}
			if email != "" {
				parts = append(parts, fmt.Sprintf("<%s>", email))
			}

			if len(parts) == 0 {
				return "[No Name]", nil
			}
			return strings.Join(parts, " "), nil
		}
		err := computed.RegisterComputedField(partnerModel, "full_name", "_compute_full_name", []string{"name", "email"}, computeFunc)
		if err != nil {
			return fmt.Errorf("failed to register full_name compute: %w", err)
		}
	}

	// Register computed fields for product.product
	// Note: Product module now handles its own computed fields via post-install hook
	// This code is kept for backward compatibility but will be skipped if product module is installed
	// project.project display_name is its name, as in the reference (whose list
	// shows display_name and keeps name column-invisible).
	if projectModel, ok := reg.Get("project.project"); ok {
		if field, ok := projectModel.Fields()["display_name"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				name, _ := record["name"].(string)
				return name, nil
			}
			if err := computed.RegisterComputedField(projectModel, "display_name", "_compute_display_name", []string{"name"}, computeFunc); err != nil {
				return fmt.Errorf("failed to register project display_name compute: %w", err)
			}
		}
	}

	productModel, ok := reg.Get("product.product")
	if ok {
		// Check if product module is installed - if so, skip (handled by module hook)
		// For now, we'll still register to support both scenarios
		// Register display_name
		if field, ok := productModel.Fields()["display_name"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				return productDisplayName(record), nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"name", "default_code"}
			}
			err := computed.RegisterComputedField(productModel, "display_name", "_compute_display_name", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register product display_name compute: %w", err)
			}
		}

		// Register margin
		if field, ok := productModel.Fields()["margin"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				listPrice, _ := getFloat64(record["list_price"])
				standardPrice, _ := getFloat64(record["standard_price"])
				margin := listPrice - standardPrice
				return margin, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"list_price", "standard_price"}
			}
			err := computed.RegisterComputedField(productModel, "margin", "_compute_margin", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register margin compute: %w", err)
			}
		}

		// Register margin_percent
		if field, ok := productModel.Fields()["margin_percent"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				listPrice, _ := getFloat64(record["list_price"])
				standardPrice, _ := getFloat64(record["standard_price"])

				if listPrice == 0 {
					return 0.0, nil
				}
				marginPercent := ((listPrice - standardPrice) / listPrice) * 100.0
				return marginPercent, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"list_price", "standard_price"}
			}
			err := computed.RegisterComputedField(productModel, "margin_percent", "_compute_margin_percent", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register margin_percent compute: %w", err)
			}
		}
	}

	// Register computed fields for sale.order.line
	//
	// The reference _compute_amount yields:
	//   price_subtotal = qty * price_unit * (1 - discount/100)
	//   price_tax      = sum of the line's percent taxes
	//   price_total    = price_subtotal + price_tax
	// ACC-TAX-003 links taxes to the line (tax_id; the reference's name for
	// this model specifically) and computes price_tax and
	// price_total from them, exactly as ACC-TAX-001 computes an
	// account.move.line's tax and total. A line with no taxes still reads
	// price_tax 0 and price_total = price_subtotal.
	//
	// This registration is the live one: it runs after the module init() that
	// modules/sales/logic.go uses, and computed.RegisterComputedField overwrites
	// the method registry entry, so the two implementations are kept identical.
	saleLineModel, ok := reg.Get("sale.order.line")
	if ok {
		if field, fieldOk := saleLineModel.Fields()["price_subtotal"]; fieldOk && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				quantity, _ := getFloat64(record["product_uom_qty"])
				priceUnit, _ := getFloat64(record["price_unit"])
				discount, _ := getFloat64(record["discount"])
				return quantity * priceUnit * (1 - discount/100), nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"product_uom_qty", "price_unit", "discount"}
			}
			err := computed.RegisterComputedField(saleLineModel, "price_subtotal", "_compute_amount", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line price_subtotal compute: %w", err)
			}
		}

		if field, fieldOk := saleLineModel.Fields()["price_tax"]; fieldOk && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				// price_tax is the line's percent taxes applied to its
				// discounted subtotal, computed the way ACC-TAX-001 computes
				// an invoice line's tax. A line with no linked taxes reads 0.
				percent, err := saleOrderLineTaxPercent(ctx, dbPool, recordID)
				if err != nil {
					return 0.0, err
				}
				if percent == 0 {
					return 0.0, nil
				}
				// Derive the tax from the rounded total, exactly as
				// account.move.line does: rounding 31.5 * 15% directly gives
				// 4.72 from the float 4.725, while the reference's 4.73 is
				// round2(36.23) - 31.5.
				base := saleOrderLineBase(record)
				total := saleRound2(base + base*percent/100)
				return saleRound2(total - base), nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"tax_id"}
			}
			err := computed.RegisterComputedField(saleLineModel, "price_tax", "_compute_amount", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line price_tax compute: %w", err)
			}
		}

		if field, fieldOk := saleLineModel.Fields()["price_total"]; fieldOk && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				base := saleOrderLineBase(record)
				percent, err := saleOrderLineTaxPercent(ctx, dbPool, recordID)
				if err != nil {
					return 0.0, err
				}
				return saleRound2(base + base*percent/100), nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"price_subtotal", "price_tax"}
			}
			err := computed.RegisterComputedField(saleLineModel, "price_total", "_compute_amount", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line price_total compute: %w", err)
			}
		}

		// qty_delivered is a stored column maintained by
		// RecomputeSaleLineQtyDelivered (see sale_delivered.go) rather than a
		// compute registered here: the reference stores it, and a stored column
		// is what lets a domain filter, group and sort on it.

		// qty_delivered_method is the selector that decides how qty_delivered
		// is maintained. sale_stock's _compute_qty_delivered_method sets
		// 'stock_move' for a line whose product type is 'consu' and the base
		// sale compute leaves everything else (services included) 'manual'.
		// godo delivers exactly the lines whose product is not a service
		// through stock moves (createSaleOrderDeliveries in
		// sale_stock_methods.go), so the same product type decides it here.
		// godo has no expense policy and no milestones, so the reference's
		// 'analytic' and 'milestones' values are registered in the selection
		// but never assigned (APP-SALE-001d).
		if field, ok := saleLineModel.Fields()["qty_delivered_method"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				const sql = `SELECT p.type
				             FROM sale_order_line l
				             LEFT JOIN product_product p ON p.id = l.product_id
				             WHERE l.id = $1`
				var productType *string
				if err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&productType); err != nil {
					return "manual", fmt.Errorf("failed to compute qty_delivered_method: %w", err)
				}
				if productType != nil && *productType != "service" {
					return "stock_move", nil
				}
				return "manual", nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"product_id"}
			}
			err := computed.RegisterComputedField(saleLineModel, "qty_delivered_method", "_compute_qty_delivered_method", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line qty_delivered_method compute: %w", err)
			}
		}

		// invoice_status mirrors core sale's _compute_invoice_status for a line
		// whose product uses the default invoice_policy 'order': qty_to_invoice
		// is the ordered quantity minus what has been invoiced. A line outside
		// state 'sale' has nothing to invoice; while qty_to_invoice is non-zero
		// it is 'to invoice'; once the invoiced quantity reaches the ordered
		// quantity it is 'invoiced'. The reference's 'upselling' branch needs
		// qty_delivered > qty_ordered, which godo cannot reach without an
		// invoice_policy='order' product being delivered more than ordered; it
		// is a recorded gap, not silently folded into another status.
		if field, ok := saleLineModel.Fields()["invoice_status"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				const sql = `SELECT COALESCE(l.qty_invoiced, 0)::float8,
				                    COALESCE(l.product_uom_qty, 0)::float8,
				                    COALESCE(o.state, '')
				             FROM sale_order_line l
				             LEFT JOIN sale_order o ON o.id = l.order_id
				             WHERE l.id = $1`
				var qtyInvoiced, qtyOrdered float64
				var state string
				if err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&qtyInvoiced, &qtyOrdered, &state); err != nil {
					return "no", fmt.Errorf("failed to compute invoice_status: %w", err)
				}
				if state != "sale" {
					return "no", nil
				}
				if math.Abs(qtyOrdered-qtyInvoiced) > 1e-9 {
					return "to invoice", nil
				}
				if qtyInvoiced >= qtyOrdered {
					return "invoiced", nil
				}
				return "no", nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"qty_invoiced", "product_uom_qty", "order_id.state"}
			}
			err := computed.RegisterComputedField(saleLineModel, "invoice_status", "_compute_invoice_status", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line invoice_status compute: %w", err)
			}
		}
	}

	// Register computed fields for sale.order
	saleOrderModel, ok := reg.Get("sale.order")
	if ok {
		// Register amount_untaxed, amount_tax, amount_total
		// These compute functions need to sum values from order lines

		// Register amount_untaxed
		field, fieldOk := saleOrderModel.Fields()["amount_untaxed"]
		if fieldOk && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				// Sum price_subtotal from all order lines for this order
				// This requires a database query to get the lines
				sql := "SELECT COALESCE(SUM(price_subtotal), 0) FROM sale_order_line WHERE order_id = $1"
				var total float64
				err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&total)
				if err != nil {
					return 0.0, fmt.Errorf("failed to compute amount_untaxed: %w", err)
				}
				return total, nil
			}
			err := computed.RegisterComputedField(saleOrderModel, "amount_untaxed", "_compute_amounts", []string{}, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order amount_untaxed compute: %w", err)
			}
		}

		// Register amount_tax = sum of line price_tax. godo has no tax model,
		// so every line's price_tax is 0 and this sums to 0; it is expressed as
		// the reference does (a sum over lines) so it stays correct if a tax
		// model is added, instead of hardcoding 0.
		if field, ok := saleOrderModel.Fields()["amount_tax"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				sql := "SELECT COALESCE(SUM(price_tax), 0) FROM sale_order_line WHERE order_id = $1"
				var tax float64
				err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&tax)
				if err != nil {
					return 0.0, fmt.Errorf("failed to compute amount_tax: %w", err)
				}
				return tax, nil
			}
			err := computed.RegisterComputedField(saleOrderModel, "amount_tax", "_compute_amounts", []string{}, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order amount_tax compute: %w", err)
			}
		}

		// Register amount_total = amount_untaxed + amount_tax, i.e. the sum of
		// each line's price_total.
		if field, ok := saleOrderModel.Fields()["amount_total"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				sql := "SELECT COALESCE(SUM(price_subtotal), 0), COALESCE(SUM(price_tax), 0) FROM sale_order_line WHERE order_id = $1"
				var untaxed, tax float64
				err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&untaxed, &tax)
				if err != nil {
					return 0.0, fmt.Errorf("failed to compute amount_total: %w", err)
				}
				return untaxed + tax, nil
			}
			err := computed.RegisterComputedField(saleOrderModel, "amount_total", "_compute_amounts", []string{}, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order amount_total compute: %w", err)
			}
		}
	}

	// Register computed fields for product.category
	categoryModel, ok := reg.Get("product.category")
	if ok {
		// Register complete_name
		if field, ok := categoryModel.Fields()["complete_name"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				name, _ := record["name"].(string)
				// For now, just return name. In a full implementation, we'd traverse parent_id
				// to build the full path like "Parent / Child / Grandchild"
				return name, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{"name", "parent_id"}
			}
			err := computed.RegisterComputedField(categoryModel, "complete_name", "_compute_complete_name", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register category complete_name compute: %w", err)
			}
		}
	}

	// Every model gets the transient onchange hook. It has to come last: the
	// handler reads the dependency graph and method registry that everything
	// above fills in. A model with no computed fields returns the caller's
	// values unchanged, which is what the RPC did for every model before this.
	registerOnchangeHandlers(dbPool, reg)

	return nil
}

// actWindowViewPair is one specific view binding on a window action: the view
// id and the mode it serves, i.e. one ir.actions.act_window.view row.
type actWindowViewPair struct {
	ID   int64
	Mode string
}

// actWindowViews reproduces Odoo 18's IrActionsActWindow._compute_views
// (odoo/addons/base/models/ir_actions.py). The reference's `views` field is not
// stored: it starts from the ordered specific view bindings, then appends a
// (False, view_mode) entry for every view_mode that has no specific view. A
// single view_id is placed ahead of those defaults when its view's type is one
// of the missing modes. false stands for "this mode has no specific view".
func actWindowViews(viewMode string, specific []actWindowViewPair, viewID int64, viewIDType string) []interface{} {
	views := make([]interface{}, 0, len(specific)+len(strings.Split(viewMode, ",")))
	got := make(map[string]bool, len(specific))
	for _, view := range specific {
		views = append(views, []interface{}{view.ID, view.Mode})
		got[view.Mode] = true
	}

	missingModes := make([]string, 0)
	for _, mode := range strings.Split(viewMode, ",") {
		if !got[mode] {
			missingModes = append(missingModes, mode)
		}
	}
	if len(missingModes) == 0 {
		return views
	}

	if viewIDType != "" {
		for i, mode := range missingModes {
			if mode != viewIDType {
				continue
			}
			missingModes = append(missingModes[:i], missingModes[i+1:]...)
			views = append(views, []interface{}{viewID, viewIDType})
			break
		}
	}
	for _, mode := range missingModes {
		views = append(views, []interface{}{false, mode})
	}
	return views
}

// actWindowSpecificViews decodes the specific view bindings godo stores in
// ir.actions.act_window.view_ids. godo has no ir.actions.act_window.view model,
// so the column holds JSON: when it carries [view_id, view_mode] pairs they seed
// `views` directly; a bare id array carries no mode and contributes nothing.
func actWindowSpecificViews(value interface{}) []actWindowViewPair {
	raw, ok := value.(string)
	if !ok || raw == "" {
		return nil
	}
	var pairs [][]interface{}
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil
	}
	specific := make([]actWindowViewPair, 0, len(pairs))
	for _, pair := range pairs {
		if len(pair) < 2 {
			continue
		}
		mode, _ := pair[1].(string)
		if mode == "" {
			continue
		}
		specific = append(specific, actWindowViewPair{ID: relationID(pair[0]), Mode: mode})
	}
	return specific
}

// registerActWindowViewsCompute wires ir.actions.act_window.views to the
// reference's _compute_views. godo stores no view_id on any module action yet,
// so in practice the list is every view_mode with a false view id; the view_id
// branch resolves the stored id's type through ir_ui_view so a future action
// that names one still reads back like the reference.
func registerActWindowViewsCompute(reg *registry.Registry, dbPool *db.Pool) error {
	model, ok := reg.Get("ir.actions.act_window")
	if !ok {
		return nil
	}
	field, ok := model.Fields()["views"]
	if !ok || field.Compute() == "" {
		return nil
	}

	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		viewMode, _ := record["view_mode"].(string)
		viewID := relationID(record["view_id"])
		viewIDType := ""
		if viewID > 0 {
			// A missing row leaves the type empty, which simply keeps the view
			// unbound rather than failing the whole read.
			_ = poolFor(ctx, dbPool).QueryRow(ctx, "SELECT type FROM ir_ui_view WHERE id = $1", viewID).Scan(&viewIDType)
		}
		return actWindowViews(viewMode, actWindowSpecificViews(record["view_ids"]), viewID, viewIDType), nil
	}
	return computed.RegisterComputedField(model, "views", "_compute_views",
		[]string{"view_mode", "view_id", "view_ids"}, computeFunc)
}

// registerOnchangeHandlers attaches the generic onchange hook to every
// registered model, so the JSON-RPC "onchange" call recomputes dependent
// computed fields instead of echoing the caller's values back. Models that
// declare Odoo @api.onchange methods get a model-specific layer on top.
func registerOnchangeHandlers(dbPool *db.Pool, reg *registry.Registry) {
	for _, modelName := range reg.List() {
		model, ok := reg.Get(modelName)
		if !ok {
			continue
		}
		generic := computed.NewOnchangeHandler(modelName, model)
		switch modelName {
		case "res.users":
			model.SetOnchange(resUsersOnchange(generic))
		case "sale.order.line":
			model.SetOnchange(saleOrderLineOnchange(dbPool, generic))
		default:
			model.SetOnchange(generic)
		}
	}
}

// saleOrderLineOnchange layers sale.order.line's Odoo-declared @api.onchange
// for product_id over the generic computed-field hook.
func saleOrderLineOnchange(dbPool *db.Pool, generic registry.OnchangeHandler) registry.OnchangeHandler {
	return func(ctx context.Context, values map[string]interface{}, changed []string, fieldsSpec map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error) {
		updated, domains, warning, err := generic(ctx, values, changed, fieldsSpec)
		if err != nil {
			return nil, nil, nil, err
		}
		if updated == nil {
			updated = map[string]interface{}{}
		}
		for field, value := range saleOrderLineProductOnchange(ctx, dbPool, values, changed) {
			updated[field] = value
		}
		return updated, domains, warning, nil
	}
}

// saleOrderLineProductOnchange reproduces the reference's product_id onchange
// on sale.order.line (odoo/addons/sale/models/sale_order_line.py, which reads
// the order's pricelist). The reference cannot run it without an order -- an
// empty order raises "Expected singleton: sale.order()" -- so callers pass the
// order_id alongside the product. godo has no pricelist rules, and the pinned
// reference's default pricelist without rules charges the product's
// list_price, which is what this fills.
//
//	name             the product's display_name, plus description_sale on a
//	                 new line when the product carries one
//	product_uom      the product's uom_id
//	price_unit       the product's list_price
//
// product_uom is not a registered godo field; the key is returned so the wire
// answer carries the reference's bare id, and the model's fields_spec filter
// drops it when the form did not ask for it.
func saleOrderLineProductOnchange(ctx context.Context, dbPool *db.Pool, values map[string]interface{}, changed []string) map[string]interface{} {
	productChanged := false
	for _, field := range changed {
		if field == "product_id" {
			productChanged = true
			break
		}
	}
	if !productChanged {
		return nil
	}
	productID, ok := saleLineRefID(values["product_id"])
	if !ok {
		return nil
	}

	var name, defaultCode, descriptionSale string
	var listPrice float64
	var uomID int64
	err := poolFor(ctx, dbPool).QueryRow(ctx,
		`SELECT name, COALESCE(default_code, ''), COALESCE(description_sale, ''),
		        COALESCE(list_price, 0)::float8, COALESCE(uom_id, 0)::int8
		 FROM product_product WHERE id = $1`, productID).
		Scan(&name, &defaultCode, &descriptionSale, &listPrice, &uomID)
	if err != nil {
		// A half-filled form can name a product that is not (yet) readable;
		// leave the three fields alone rather than failing the whole onchange.
		return nil
	}

	lineName := productDisplayName(map[string]interface{}{"name": name, "default_code": defaultCode})
	if descriptionSale != "" {
		lineName += "\n" + descriptionSale
	}
	effects := map[string]interface{}{"name": lineName, "price_unit": listPrice}
	if uomID > 0 {
		effects["product_uom"] = uomID
	}
	return effects
}

// saleLineRefID accepts the shapes a many2one value can arrive in: a bare
// number, a JSON number, or a recordset pair such as [id, "display name"].
func saleLineRefID(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), v == float64(int64(v))
	case json.Number:
		parsed, err := v.Int64()
		return parsed, err == nil
	case []interface{}:
		if len(v) == 0 {
			return 0, false
		}
		return saleLineRefID(v[0])
	case []int64:
		if len(v) == 0 {
			return 0, false
		}
		return v[0], true
	default:
		return 0, false
	}
}

// resUsersOnchange layers res.users' Odoo-declared @api.onchange methods over
// the generic computed-field hook.
func resUsersOnchange(generic registry.OnchangeHandler) registry.OnchangeHandler {
	return func(ctx context.Context, values map[string]interface{}, changed []string, fieldsSpec map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error) {
		updated, domains, warning, err := generic(ctx, values, changed, fieldsSpec)
		if err != nil {
			return nil, nil, nil, err
		}
		if updated == nil {
			updated = map[string]interface{}{}
		}
		for field, value := range resUsersOnchangeEffects(values, changed) {
			updated[field] = value
		}
		return updated, domains, warning, nil
	}
}

// resUsersOnchangeEffects implements res.users.on_change_login: when the login
// the user typed is a single well-formed email address, it becomes the email.
// Odoo assigns unconditionally, so an existing email is overwritten.
func resUsersOnchangeEffects(values map[string]interface{}, changed []string) map[string]interface{} {
	loginChanged := false
	for _, field := range changed {
		if field == "login" {
			loginChanged = true
			break
		}
	}
	if !loginChanged {
		return nil
	}
	login, _ := values["login"].(string)
	if login == "" || !singleEmailRE.MatchString(login) {
		return nil
	}
	return map[string]interface{}{"email": login}
}

// getFloat64 safely converts interface{} to float64
func getFloat64(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case int32:
		return float64(val), true
	case pgtype.Numeric:
		f, err := val.Float64Value()
		if err != nil {
			return 0.0, false
		}
		return f.Float64, true
	default:
		return 0.0, false
	}
}

// saleRound2 rounds to two decimals, the currency precision ACC-TAX-001 uses
// for the invoice line's amounts.
func saleRound2(v float64) float64 {
	return math.Round(v*100) / 100
}

// saleOrderLineBase is the line's discounted untaxed amount before rounding:
// quantity * price_unit * (1 - discount/100).
func saleOrderLineBase(record map[string]interface{}) float64 {
	quantity, _ := getFloat64(record["product_uom_qty"])
	priceUnit, _ := getFloat64(record["price_unit"])
	discount, _ := getFloat64(record["discount"])
	return saleRound2(quantity * priceUnit * (1 - discount/100))
}

// saleOrderLineTaxPercent sums the rates of the percent taxes linked to the
// line through sale_order_line_account_tax_rel, the junction ACC-TAX-003 adds.
// It returns 0 for an unsaved line, when no pool is available (a unit-test
// context), when the junction table is absent, or when the line carries no
// percent tax -- a tax-free line keeps the reference's price_tax 0.
func saleOrderLineTaxPercent(ctx context.Context, dbPool *db.Pool, lineID int64) (float64, error) {
	if lineID <= 0 {
		return 0, nil
	}
	pool := poolFor(ctx, dbPool)
	if pool == nil {
		return 0, nil
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.account_tax') IS NOT NULL
		AND to_regclass('public.sale_order_line_account_tax_rel') IS NOT NULL`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("failed to check sale order line tax tables: %w", err)
	}
	if !exists {
		return 0, nil
	}
	var percent pgtype.Numeric
	err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(t.amount), 0)
		FROM sale_order_line_account_tax_rel rel
		JOIN account_tax t ON t.id = rel.account_tax_id
		WHERE rel.sale_order_line_id = $1
		  AND t.amount_type = 'percent'
		  AND t.active IS NOT FALSE`, lineID).Scan(&percent)
	if err != nil {
		return 0, fmt.Errorf("failed to read sale order line taxes: %w", err)
	}
	value, err := percent.Float64Value()
	if err != nil || !value.Valid {
		return 0, nil
	}
	return value.Float64, nil
}
