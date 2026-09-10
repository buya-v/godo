-- Seeded view definitions still name fields that were renamed.
--
-- Renaming a field means updating three things: the model registration, the
-- module's data XML (so fresh installs are right), and the ir_ui_view rows
-- already seeded in existing databases. The third was missed for three views,
-- so an existing install renders a list with the column silently absent -- a
-- field the view names but the model does not register is dropped, not an
-- error. The sale.order.line list lost its Quantity column exactly that way,
-- which an E2E test caught.
--
-- Every statement is scoped by model on purpose. `quantity` is a REAL field on
-- stock.quant that was never renamed; a blanket substitution across ir_ui_view
-- would have broken two working views to fix one broken one.

-- sale.order.line.quantity -> product_uom_qty
UPDATE ir_ui_view
SET arch = replace(arch, 'name="quantity"', 'name="product_uom_qty"')
WHERE model = 'sale.order.line' AND arch LIKE '%name="quantity"%';

-- The sale.order form embeds a nested list of its lines, so it carries the
-- line's field names too, plus the parent's own one2many.
UPDATE ir_ui_view
SET arch = replace(replace(arch, 'name="quantity"', 'name="product_uom_qty"'),
                   'name="order_lines"', 'name="order_line"')
WHERE model = 'sale.order'
  AND (arch LIKE '%name="quantity"%' OR arch LIKE '%name="order_lines"%');

-- stock.location.parent_id -> location_id. Scoped to stock.location: parent_id
-- is a real field on ir.ui.menu, res.partner and product.category.
UPDATE ir_ui_view
SET arch = replace(arch, 'name="parent_id"', 'name="location_id"')
WHERE model = 'stock.location' AND arch LIKE '%name="parent_id"%';
