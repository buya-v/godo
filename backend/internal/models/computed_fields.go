package models

import (
	"context"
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
// a contact that is not a company is prefixed with its company, as
// "Acme, John", and the whole string is stripped. The reference invents no
// placeholder for a nameless partner, so an empty name yields "" (or "Acme,"
// for a nameless contact under a company).
//
// prefix is the resolved commercial_company_name -- the nearest ancestor that
// is a company, falling back to the direct parent's name -- and hasParent
// records whether a parent row exists at all. A company and a parentless
// contact get no prefix. The prefix is resolved from the database by
// partnerParentPrefix; keeping the formatting here pure makes it testable
// without a live connection.
func partnerDisplayName(record map[string]interface{}, prefix string, hasParent bool) string {
	name, _ := record["name"].(string)
	if !hasParent {
		return strings.TrimSpace(name)
	}
	return strings.TrimSpace(prefix + ", " + name)
}

// partnerParentPrefix resolves the name res.partner._get_complete_name prefixes
// a contact's complete name with, plus whether the contact has a parent. The
// reference prefixes when the record is not a company and has a parent
// (godo has no company_name field, so that leg of the guard cannot fire):
//
//	partner.commercial_company_name or partner.parent_id.name
//
// commercial_company_name is the name of the nearest ancestor (including self)
// that is a company, or empty when the chain has none; in that case the direct
// parent's name is used. The whole ancestor chain is walked because a contact's
// parent may itself only be a contact under a company, e.g. grandchild ->
// contact -> company renders "Company, Grandchild". Returns ("", false) for a
// company, a parentless contact, or an unresolved parent chain so the caller
// falls back to the bare name.
func partnerParentPrefix(ctx context.Context, dbPool *db.Pool, record map[string]interface{}) (string, bool) {
	if dbPool == nil {
		return "", false
	}
	if isCompany, _ := record["is_company"].(bool); isCompany {
		return "", false
	}
	parentID := relationID(record["parent_id"])
	if parentID <= 0 {
		return "", false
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
		return "", false
	}
	defer rows.Close()

	directParent := ""
	found := false
	for rows.Next() {
		var name *string
		var isCompany *bool
		if err := rows.Scan(&name, &isCompany); err != nil {
			return "", false
		}
		current := ""
		if name != nil {
			current = *name
		}
		if !found {
			directParent = current
			found = true
		}
		if isCompany != nil && *isCompany {
			return current, true
		}
	}
	if !found {
		// parent_id points at a row that does not exist: no prefix to add.
		return "", false
	}
	return directParent, true
}

// partnerPrefix is the resolved prefix for one partner plus whether a parent
// row exists at all; it is partnerParentPrefix's two return values grouped so
// a whole Read's worth can travel through a context.
type partnerPrefix struct {
	prefix    string
	hasParent bool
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
// name, falling back to the direct parent's name, and an entry with
// hasParent=false means no parent row exists (or the record is a company / has
// no parent_id), matching the single-record resolver exactly. Records that need
// no chain walk are answered without a query.
func batchedPartnerPrefixes(ctx context.Context, dbPool *db.Pool, records []map[string]interface{}) map[int64]partnerPrefix {
	prefixes := make(map[int64]partnerPrefix, len(records))
	startIDs := make([]int64, 0, len(records))
	for _, record := range records {
		recordID := relationID(record["id"])
		if recordID <= 0 {
			continue
		}
		if isCompany, _ := record["is_company"].(bool); isCompany || relationID(record["parent_id"]) <= 0 {
			prefixes[recordID] = partnerPrefix{}
			continue
		}
		startIDs = append(startIDs, recordID)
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
	companyName := make(map[int64]string, len(startIDs))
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
		if _, seen := companyName[rootID]; !seen && isCompany != nil && *isCompany {
			companyName[rootID] = current
		}
	}
	for _, recordID := range startIDs {
		parent, found := directParent[recordID]
		if !found {
			// parent_id points at a row that does not exist.
			prefixes[recordID] = partnerPrefix{}
			continue
		}
		if name, ok := companyName[recordID]; ok {
			prefixes[recordID] = partnerPrefix{prefix: name, hasParent: true}
			continue
		}
		prefixes[recordID] = partnerPrefix{prefix: parent, hasParent: true}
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
			return partnerDisplayName(record, prepared.prefix, prepared.hasParent), nil
		}
		prefix, hasParent := partnerParentPrefix(ctx, poolFor(ctx, dbPool), record)
		return partnerDisplayName(record, prefix, hasParent), nil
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
	//   price_tax      = sum of line taxes (0 in godo: no tax model)
	//   price_total    = price_subtotal + price_tax
	// godo has no account.tax model, so price_tax is a constant 0 and
	// price_total equals price_subtotal. That absent tax model is a recorded
	// gap; no tax is invented. Rounding to the column's NUMERIC(15,2) happens
	// on store, matching the reference's currency-precision result for these
	// values.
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
				// No tax model in godo: the reference's price_tax is always 0
				// for a line without taxes. Follow-up gap, not invented tax.
				return 0.0, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{}
			}
			err := computed.RegisterComputedField(saleLineModel, "price_tax", "_compute_amount", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line price_tax compute: %w", err)
			}
		}

		if field, fieldOk := saleLineModel.Fields()["price_total"]; fieldOk && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				subtotal, _ := getFloat64(record["price_subtotal"])
				tax, _ := getFloat64(record["price_tax"])
				return subtotal + tax, nil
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

		// qty_delivered mirrors sale_stock's _compute_qty_delivered /
		// _get_outgoing_incoming_moves for a line whose qty_delivered_method is
		// stock_move: it sums the line's done moves. A done move out to a
		// customer adds; a done move back from the customer subtracts only when
		// to_refund is set, since a return that merely puts stock back does not
		// lower the delivered quantity. A move that reverses another
		// (origin_returned_move_id set) is only outgoing itself when to_refund
		// is set, matching the reference's `not origin_returned_move_id or
		// to_refund` guard. Cancelled moves and moves of another product are
		// excluded, as the reference filters them; godo has no scrapped column
		// or inter-company transit location, so neither can appear in the sum.
		// The line's product is compared in SQL so a move that was re-pointed
		// at another product cannot count, matching the reference's
		// `self.product_id == r.product_id`.
		if field, ok := saleLineModel.Fields()["qty_delivered"]; ok && field.Compute() != "" {
			computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
				const sql = `SELECT COALESCE(SUM(
					CASE
						WHEN COALESCE(dst.usage, '') = 'customer'
						     AND (m.origin_returned_move_id IS NULL OR m.to_refund) THEN m.quantity
						WHEN m.origin_returned_move_id IS NOT NULL
						     AND m.to_refund
						     AND COALESCE(src.usage, '') = 'customer' THEN -m.quantity
						ELSE 0
					END
				), 0)::float8
				FROM stock_move m
				LEFT JOIN stock_location dst ON dst.id = m.location_dest_id
				LEFT JOIN stock_location src ON src.id = m.location_id
				WHERE m.sale_line_id = $1
				  AND m.state = 'done'
				  AND m.product_id = (SELECT product_id FROM sale_order_line WHERE id = $1)`
				var delivered float64
				if err := poolFor(ctx, dbPool).QueryRow(ctx, sql, recordID).Scan(&delivered); err != nil {
					return 0.0, fmt.Errorf("failed to compute qty_delivered: %w", err)
				}
				return delivered, nil
			}
			depends := field.Depends()
			if len(depends) == 0 {
				depends = []string{}
			}
			err := computed.RegisterComputedField(saleLineModel, "qty_delivered", "_compute_qty_delivered", depends, computeFunc)
			if err != nil {
				return fmt.Errorf("failed to register sale.order.line qty_delivered compute: %w", err)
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
	registerOnchangeHandlers(reg)

	return nil
}

// registerOnchangeHandlers attaches the generic onchange hook to every
// registered model, so the JSON-RPC "onchange" call recomputes dependent
// computed fields instead of echoing the caller's values back. Models that
// declare Odoo @api.onchange methods get a model-specific layer on top.
func registerOnchangeHandlers(reg *registry.Registry) {
	for _, modelName := range reg.List() {
		model, ok := reg.Get(modelName)
		if !ok {
			continue
		}
		generic := computed.NewOnchangeHandler(modelName, model)
		if modelName == "res.users" {
			model.SetOnchange(resUsersOnchange(generic))
			continue
		}
		model.SetOnchange(generic)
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
