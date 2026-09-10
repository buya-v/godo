UPDATE ir_ui_view
SET arch = replace(arch, 'name="product_uom_qty"', 'name="quantity"')
WHERE model = 'sale.order.line' AND arch LIKE '%name="product_uom_qty"%';

UPDATE ir_ui_view
SET arch = replace(replace(arch, 'name="product_uom_qty"', 'name="quantity"'),
                   'name="order_line"', 'name="order_lines"')
WHERE model = 'sale.order'
  AND (arch LIKE '%name="product_uom_qty"%' OR arch LIKE '%name="order_line"%');

UPDATE ir_ui_view
SET arch = replace(arch, 'name="location_id"', 'name="parent_id"')
WHERE model = 'stock.location' AND arch LIKE '%name="location_id"%';
