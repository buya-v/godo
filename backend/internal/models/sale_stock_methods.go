package models

import (
	"context"
	"fmt"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/registry"
)

// registerSaleOrderStockMethods wires sale.order.delivery_count, the
// reference's non-stored integer count of the order's transfers.
//
// sale_stock/models/sale_order.py declares delivery_count as
// fields.Integer('Delivery Orders', compute='_compute_delivery_count') with no
// store flag, and _compute_delivery_count assigns len(self.picking_ids); it
// filters on nothing, so a cancelled transfer and a return both stay in the
// count. Measured on the pinned reference (APP-ACC-001s): an order confirmed
// for a storable product reported picking_ids=[<delivery>] and
// delivery_count=1, and cancelling that transfer left delivery_count at 1 and
// the cancelled picking inside picking_ids.
//
// godo reads the count straight from the existing stock_picking.sale_id
// column, so no migration or new table is involved. The field is declared
// (modules/sales/models.go) with compute="_compute_delivery_count"; this only
// registers the per-record compute against the live model, following the
// non-stored shape registerMailMessageNeedaction uses.
func registerSaleOrderStockMethods(dbPool *db.Pool, reg *registry.Registry) {
	modelDef, ok := reg.Get("sale.order")
	if !ok || !reg.Exists("stock.picking") {
		return
	}
	if _, ok := modelDef.Fields()["delivery_count"]; !ok {
		return
	}
	if err := computed.RegisterComputedField(modelDef, "delivery_count", "_compute_delivery_count",
		[]string{"picking_ids"},
		func(ctx context.Context, recordID int64, _ map[string]interface{}) (interface{}, error) {
			if recordID <= 0 {
				return 0, nil
			}
			var count int64
			if err := poolFor(ctx, dbPool).QueryRow(ctx,
				`SELECT COUNT(*) FROM stock_picking WHERE sale_id = $1`, recordID).Scan(&count); err != nil {
				return 0, fmt.Errorf("failed to compute sale.order.delivery_count: %w", err)
			}
			return count, nil
		}); err != nil {
		return
	}
}

// createSaleOrderDeliveries reproduces the sale_stock half of sale.order
// action_confirm: every order line whose product is not a service launches an
// outgoing stock.picking that carries one stock.move per line, and the picking
// is then confirmed, which reserves the deliverable quantity.
//
// The pinned reference does not look at is_storable here: a "consu" product
// with is_storable false still produces a delivery, so the trigger is simply
// the product type (anything but "service"). The picking copies the order's
// partner, takes its source/destination from the outgoing operation type
// (falling back to the seeded internal/customer locations), and records the
// sale order's name as its origin. The reference numbers the transfer from the
// outgoing operation type's sequence (stock.picking._compute_name:
// picking_type_id.sequence_id.next_by_id()), which for the base warehouse
// yields WH/OUT/NNNNN; godo now draws from the same sequence, and falls back to
// <sequence_code><picking id> only when the type has no sequence. The reference
// also stamps each move with a sale_line_id link. godo's
// stock.move.sale_line_id is declared by the inventory module (migration
// 000006) and set here, so a delivery move links back to the sale.order.line
// it fulfils. sale.order.line.qty_delivered reads that link: it is a stored
// column (sales migration 000007) that RecomputeSaleLineQtyDelivered refreshes
// when the move's transfer is validated, cancelled or returned.
func createSaleOrderDeliveries(ctx context.Context, pool *db.Pool, reg *registry.Registry, orderIDs []int64) error {
	if pool == nil || reg == nil || !reg.Exists("sale.order") || !reg.Exists("sale.order.line") ||
		!reg.Exists("product.product") || !reg.Exists("stock.picking") ||
		!reg.Exists("stock.picking.type") || !reg.Exists("stock.move") {
		return nil
	}
	for _, orderID := range orderIDs {
		if err := createSaleOrderDelivery(ctx, pool, orderID); err != nil {
			return err
		}
	}
	return nil
}

func createSaleOrderDelivery(ctx context.Context, pool *db.Pool, orderID int64) error {
	var (
		orderName string
		partnerID *int64
		companyID *int64
	)
	if err := pool.QueryRow(ctx,
		`SELECT name, partner_id, company_id FROM sale_order WHERE id = $1`, orderID).
		Scan(&orderName, &partnerID, &companyID); err != nil {
		return fmt.Errorf("read sale.order %d for delivery: %w", orderID, err)
	}

	// Confirming an order that already carries its outgoing transfer must not
	// create a second one.
	var existing int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM stock_picking p
		 LEFT JOIN stock_picking_type t ON t.id = p.picking_type_id
		 WHERE p.origin = $1 AND t.code = 'outgoing'`, orderName).Scan(&existing); err != nil {
		return fmt.Errorf("check existing delivery for %s: %w", orderName, err)
	}
	if existing > 0 {
		return nil
	}

	var (
		typeID       int64
		sequenceCode string
		srcID, dstID *int64
	)
	if err := pool.QueryRow(ctx,
		`SELECT id, COALESCE(sequence_code, ''), default_location_src_id, default_location_dest_id
		 FROM stock_picking_type WHERE code = 'outgoing'
		 ORDER BY (company_id IS NOT DISTINCT FROM $1) DESC, id LIMIT 1`, companyID).
		Scan(&typeID, &sequenceCode, &srcID, &dstID); err != nil {
		return fmt.Errorf("resolve outgoing picking type for %s: %w", orderName, err)
	}
	src, err := deliveryLocation(ctx, pool, srcID, "internal")
	if err != nil {
		return fmt.Errorf("resolve delivery source for %s: %w", orderName, err)
	}
	dst, err := deliveryLocation(ctx, pool, dstID, "customer")
	if err != nil {
		return fmt.Errorf("resolve delivery destination for %s: %w", orderName, err)
	}

	type line struct {
		id        int64
		name      string
		productID int64
		qty       float64
	}
	rows, err := pool.Query(ctx,
		`SELECT l.id, COALESCE(p.name, ''), l.product_id, COALESCE(l.product_uom_qty, 0)::float8
		 FROM sale_order_line l
		 JOIN product_product p ON p.id = l.product_id
		 WHERE l.order_id = $1
		   AND l.product_id IS NOT NULL
		   AND COALESCE(p.type, 'consu') <> 'service'
		   AND COALESCE(l.product_uom_qty, 0) > 0
		 ORDER BY l.sequence, l.id`, orderID)
	if err != nil {
		return fmt.Errorf("load deliverable lines for %s: %w", orderName, err)
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.id, &l.name, &l.productID, &l.qty); err != nil {
			rows.Close()
			return fmt.Errorf("scan deliverable line for %s: %w", orderName, err)
		}
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read deliverable lines for %s: %w", orderName, err)
	}
	if len(lines) == 0 {
		return nil
	}

	// name is NOT NULL. The reference computes it from the operation type's
	// sequence; use that when the type has one and otherwise keep the legacy
	// <sequence_code><picking id> placeholder, filled in once the id is known.
	pickingName, hasSequenceName, err := nextPickingName(ctx, pool, typeID)
	if err != nil {
		return fmt.Errorf("name delivery for %s: %w", orderName, err)
	}
	placeholder := hasSequenceName
	if !hasSequenceName {
		pickingName = orderName
	}
	var pickingID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO stock_picking
		   (name, origin, sale_id, state, picking_type_id, partner_id, location_id, location_dest_id, company_id)
		 VALUES ($1, $2, $3, 'draft', $4, $5, $6, $7, $8)
		 RETURNING id`,
		pickingName, orderName, orderID, typeID, partnerID, src, dst, companyID).Scan(&pickingID); err != nil {
		return fmt.Errorf("create delivery for %s: %w", orderName, err)
	}
	if !placeholder {
		if _, err := pool.Exec(ctx,
			`UPDATE stock_picking SET name = $2 WHERE id = $1`,
			pickingID, formatDeliveryName(sequenceCode, pickingID)); err != nil {
			return fmt.Errorf("name delivery %d: %w", pickingID, err)
		}
	}

	for _, l := range lines {
		if _, err := pool.Exec(ctx,
			`INSERT INTO stock_move
			   (name, product_id, product_uom_qty, quantity, location_id, location_dest_id,
			    picking_id, company_id, state, reference, sale_line_id)
			 VALUES ($1, $2, $3, 0, $4, $5, $6, $7, 'draft', $8, $9)`,
			l.name, l.productID, l.qty, src, dst, pickingID, companyID, orderName, l.id); err != nil {
			return fmt.Errorf("create delivery move for %s: %w", orderName, err)
		}
	}

	if err := confirmPicking(ctx, pool, pickingID); err != nil {
		return fmt.Errorf("confirm delivery for %s: %w", orderName, err)
	}
	return nil
}

// cancelSaleOrderDeliveries is the sale_stock half of sale.order
// action_cancel: the reference cancels the order's transfers that are not done
// (picking_ids.action_cancel), releasing their reservations. godo links an
// order to its transfers through the transfer's origin, the order name.
func cancelSaleOrderDeliveries(ctx context.Context, pool *db.Pool, reg *registry.Registry, orderIDs []int64) error {
	if pool == nil || reg == nil || !reg.Exists("stock.picking") || len(orderIDs) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx,
		`SELECT p.id FROM stock_picking p
		 JOIN sale_order o ON o.name = p.origin
		 WHERE o.id = ANY($1) AND p.state NOT IN ('done', 'cancel')
		 ORDER BY p.id`, orderIDs)
	if err != nil {
		return fmt.Errorf("load transfers of sale orders %v: %w", orderIDs, err)
	}
	var pickingIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("scan transfer of sale orders %v: %w", orderIDs, err)
		}
		pickingIDs = append(pickingIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read transfers of sale orders %v: %w", orderIDs, err)
	}
	for _, id := range pickingIDs {
		if err := cancelPicking(ctx, pool, id); err != nil {
			return err
		}
	}
	return nil
}

// deliveryLocation returns the operation type's configured location, or the
// first active location with the given usage when the type leaves it empty.
func deliveryLocation(ctx context.Context, pool *db.Pool, configured *int64, usage string) (int64, error) {
	if configured != nil && *configured != 0 {
		return *configured, nil
	}
	var id int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM stock_location WHERE usage = $1 AND active ORDER BY id LIMIT 1`, usage).Scan(&id); err != nil {
		return 0, fmt.Errorf("find %s location: %w", usage, err)
	}
	return id, nil
}

func formatDeliveryName(sequenceCode string, id int64) string {
	code := strings.TrimSpace(sequenceCode)
	if code == "" {
		code = "OUT"
	}
	return fmt.Sprintf("%s/%05d", code, id)
}
