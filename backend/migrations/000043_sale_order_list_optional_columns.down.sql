UPDATE ir_ui_view
SET arch = '<list string="Sales Orders">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="date_order"/>
    <field name="validity_date"/>
    <field name="user_id"/>
    <field name="amount_untaxed"/>
    <field name="amount_tax"/>
    <field name="amount_total"/>
    <field name="state"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'sale.order' AND type = 'list' AND name = 'sale.order.list';
