-- VIEW-001 review of 000042: the reference's sale.order list declares
-- validity_date, amount_untaxed and amount_tax with optional="hide" -- present
-- in the arch, hidden until the user enables them in the column picker (checked
-- live with get_views on the pinned reference). 000042 added the three fields
-- without the attribute, so godo's list rendered three columns the reference
-- keeps hidden (view-arch.spec.ts "list view renders its arch-declared columns"
-- failed on it). godo's view endpoint honours optional="hide", so the arch now
-- carries the reference's attribute. Only these three fields change.
UPDATE ir_ui_view
SET arch = '<list string="Sales Orders">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="date_order"/>
    <field name="validity_date" optional="hide"/>
    <field name="user_id"/>
    <field name="amount_untaxed" optional="hide"/>
    <field name="amount_tax" optional="hide"/>
    <field name="amount_total"/>
    <field name="state"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'sale.order' AND type = 'list' AND name = 'sale.order.list';
