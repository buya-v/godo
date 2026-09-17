-- APP-SALE-001d: store sale.order.line.qty_delivered_method, the selector
-- that decides how a line's delivered quantity is maintained.
--
-- The pinned reference declares
-- sale/models/sale_order_line.py
--   qty_delivered_method = fields.Selection(
--       selection=[('manual', 'Manual'),
--                  ('analytic', 'Analytic From Expenses'),
--                  ('stock_move', 'Stock Moves'),
--                  ('milestones', 'Milestones')],
--       compute='_compute_qty_delivered_method', store=True, precompute=True)
-- whose base compute sets 'analytic' for a consu product with an
-- expense_policy and 'manual' otherwise, and sale_stock overrides it to set
-- 'stock_move' for a line that is not an expense whose product type is
-- 'consu'. godo has no expense policy and no milestones, so only the
-- stock_move and manual branches exist: a line godo delivers through stock
-- moves is 'stock_move' and every other line (services included) is 'manual'.
-- The column is written by the _compute_qty_delivered_method registration in
-- internal/models/computed_fields.go; this migration adds the stored column
-- and backfills existing lines from the product type so a pre-existing line
-- reads a value too.
ALTER TABLE sale_order_line ADD COLUMN IF NOT EXISTS qty_delivered_method VARCHAR(50);

UPDATE sale_order_line l
   SET qty_delivered_method = CASE
           WHEN p.type IS NOT NULL AND p.type <> 'service' THEN 'stock_move'
           ELSE 'manual'
       END
  FROM product_product p
 WHERE l.product_id = p.id
   AND l.qty_delivered_method IS NULL;

UPDATE sale_order_line
   SET qty_delivered_method = 'manual'
 WHERE qty_delivered_method IS NULL;

COMMENT ON COLUMN sale_order_line.qty_delivered_method IS
    'Method to update delivered qty (sale.order.line.qty_delivered_method): stock_move for a line delivered through stock moves, manual otherwise';
