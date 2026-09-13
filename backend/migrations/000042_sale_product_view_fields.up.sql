-- VIEW-001: sale.order and product.product's served arches must show every
-- registered field the pinned Odoo 18 reference view also shows.
--
-- The differential fixture (view_arch_extended_differential_test.go) compares
-- the reference's list/form/search arch, fetched with get_views, against godo's
-- GET /api/v1/views/<model>/<type>. godo was missing registered reference
-- fields: sale.order's list lacked amount_untaxed/amount_tax/validity_date, its
-- form lacked opportunity_id/origin, and it had no search arch; product.product
-- had no arch at all (the product module's data/views.xml is not in its
-- manifest, so it is never installed), so even its registered list/form fields
-- and search were unreachable.
--
-- Only gaps are filled here. Fields the reference shows that godo does not
-- register (team_id, project_id, qty_available, lst_price, product_tmpl_id,
-- tag_ids, tracking, ...), the REF-001 generation renames, and values godo has
-- no column for are deliberately not invented. sale.order list/form rows come
-- from the sales module, so they are updated by name (their exact seeded names)
-- and the module XML is updated alongside this migration for fresh installs;
-- the search row and every product.product row are inserted under explicit
-- names only when absent.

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
                <field name="opportunity_id"/>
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
                    <field name="origin"/>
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

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'sale.order', 'search', 'sale.order.search',
'<search string="Sales Orders">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="user_id"/>
    <field name="order_line"/>
</search>', 20, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'sale.order' AND type = 'search' AND name = 'sale.order.search'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'product.product', 'list', 'product.product.list',
'<list string="Products" default_order="name">
    <field name="name"/>
    <field name="default_code" optional="show"/>
    <field name="list_price" optional="show"/>
    <field name="standard_price" optional="show"/>
    <field name="categ_id" optional="hide"/>
    <field name="type" optional="hide"/>
    <field name="barcode" optional="hide"/>
    <field name="uom_id" optional="hide"/>
    <field name="active" optional="hide"/>
</list>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'product.product' AND type = 'list' AND name = 'product.product.list'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'product.product', 'form', 'product.product.form',
'<form string="Product">
    <sheet>
        <group>
            <group string="General Information">
                <field name="name"/>
                <field name="type"/>
                <field name="categ_id"/>
                <field name="default_code"/>
                <field name="barcode"/>
                <field name="is_storable"/>
            </group>
            <group string="Pricing">
                <field name="list_price"/>
                <field name="standard_price"/>
                <field name="uom_id"/>
            </group>
        </group>
        <group>
            <group string="Sales &amp; Purchase">
                <field name="sale_ok"/>
                <field name="purchase_ok"/>
            </group>
            <group string="Status">
                <field name="active"/>
            </group>
        </group>
        <group>
            <field name="description"/>
            <field name="description_sale"/>
        </group>
    </sheet>
</form>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'product.product' AND type = 'form' AND name = 'product.product.form'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'product.product', 'search', 'product.product.search',
'<search string="Products">
    <field name="name"/>
    <field name="categ_id"/>
</search>', 20, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'product.product' AND type = 'search' AND name = 'product.product.search'
);
