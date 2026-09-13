-- Revert VIEW-001 sale.order/product.product gap fill. The rows inserted under
-- an explicit name are removed; the sales module rows updated by name are
-- restored to the arch the module seeded.

DELETE FROM ir_ui_view
WHERE model = 'sale.order' AND type = 'search' AND name = 'sale.order.search';

DELETE FROM ir_ui_view
WHERE model = 'product.product' AND type = 'list' AND name = 'product.product.list';

DELETE FROM ir_ui_view
WHERE model = 'product.product' AND type = 'form' AND name = 'product.product.form';

DELETE FROM ir_ui_view
WHERE model = 'product.product' AND type = 'search' AND name = 'product.product.search';

UPDATE ir_ui_view
SET arch = '<list string="Sales Orders">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="date_order"/>
    <field name="user_id"/>
    <field name="amount_untaxed"/>
    <field name="amount_tax"/>
    <field name="amount_total"/>
    <field name="state"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'sale.order' AND type = 'list' AND name = 'sale.order.list';

UPDATE ir_ui_view
SET arch = '<form string="Sales Order">
    <header>
        <field name="state" widget="statusbar" statusbar_visible="draft,sent,sale,done"/>
    </header>
    <sheet>
        <group>
            <group>
                <field name="name"/>
                <field name="partner_id"/>
                <field name="date_order"/>
            </group>
            <group>
                <field name="user_id"/>
                <field name="company_id"/>
                <field name="validity_date"/>
            </group>
        </group>
        <notebook>
            <page string="Order Lines">
                <field name="order_line">
                    <list editable="bottom">
                        <field name="sequence" widget="handle"/>
                        <field name="product_id"/>
                        <field name="name"/>
                        <field name="product_uom_qty"/>
                        <field name="price_unit"/>
                        <field name="discount"/>
                        <field name="price_subtotal"/>
                    </list>
                </field>
            </page>
            <page string="Other Info">
                <group>
                    <field name="note"/>
                </group>
            </page>
        </notebook>
        <group class="oe_subtotal_footer">
            <field name="amount_untaxed"/>
            <field name="amount_tax"/>
            <field name="amount_total" class="oe_subtotal_footer_separator"/>
        </group>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'sale.order' AND type = 'form' AND name = 'sale.order.form';
