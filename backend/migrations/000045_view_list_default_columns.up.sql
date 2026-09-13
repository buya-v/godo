-- VIEW-001: list arches must show the same columns by default, in the same
-- order, as the pinned Odoo 18 reference.
--
-- The differential fixtures (view_arch_differential_test.go,
-- view_arch_extended_differential_test.go,
-- view_arch_crm_project_stock_differential_test.go) used to compare field sets
-- only, so a list passed while godo showed columns the reference hides by
-- default: sale.order showed state and ordered partner_id before date_order
-- (a0d10ed), product.product showed list_price, res.partner showed name and
-- is_company, and crm.lead/project.task carried visible columns the reference
-- marks optional="hide". They now also compare the reference's default-visible
-- columns (no optional="hide" and no static column_invisible="True", restricted
-- to the fields godo registers) against the columns godo's /api/v1/views marks
-- visible, in arch order. A REF-001 generation rename keeps the reference
-- column's visibility under godo's name: project.task user_id stands for the
-- reference's visible user_ids and product.product list_price for its visible
-- lst_price, so both stay shown.
--
-- This migration aligns only the lists whose default columns differ; the module
-- view XML is updated alongside for fresh installs (res.partner and
-- product.product have no installed module XML, so their rows come from core
-- migrations 000016/000041 and 000042 respectively). stock.picking, project.task
-- and crm.lead's non-list views already match. A context-dependent
-- column_invisible, such as project.task's project_id, counts as visible because
-- Odoo resolves it per request; such a field stays visible here.

UPDATE ir_ui_view
SET arch = '<list>
    <field name="display_name"/>
    <field name="phone" optional="show"/>
    <field name="email" optional="show"/>
    <field name="city" optional="show"/>
    <field name="company_id" optional="show"/>
    <field name="name" optional="hide"/>
    <field name="country" optional="hide"/>
    <field name="is_company" optional="hide"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List';

UPDATE ir_ui_view
SET arch = '<list string="Sales Orders">
    <field name="name"/>
    <field name="date_order" optional="show"/>
    <field name="partner_id"/>
    <field name="user_id" optional="show"/>
    <field name="amount_total" optional="show"/>
    <field name="validity_date" optional="hide"/>
    <field name="amount_untaxed" optional="hide"/>
    <field name="amount_tax" optional="hide"/>
    <field name="state" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'sale.order' AND type = 'list' AND name = 'sale.order.list';

UPDATE ir_ui_view
SET arch = '<list string="Products" default_order="name">
    <field name="default_code" optional="show"/>
    <field name="name"/>
    <field name="list_price" optional="show"/>
    <field name="standard_price" optional="show"/>
    <field name="categ_id" optional="hide"/>
    <field name="type" optional="hide"/>
    <field name="barcode" optional="hide"/>
    <field name="uom_id" optional="hide"/>
    <field name="active" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'product.product' AND type = 'list' AND name = 'product.product.list';

-- stock.picking's corrected 000044 INSERT is guarded by NOT EXISTS, so a
-- database that applied the pre-correction 000044 keeps its visible user_id,
-- date_deadline, date_done, backorder_id and picking_type_id columns. Converge
-- it explicitly; on a fresh install this rewrites the same arch.
UPDATE ir_ui_view
SET arch = '<list string="Transfers" default_order="scheduled_date desc">
    <field name="priority" optional="show"/>
    <field name="name"/>
    <field name="partner_id" optional="show"/>
    <field name="user_id" optional="hide"/>
    <field name="scheduled_date" optional="show"/>
    <field name="date_deadline" optional="hide"/>
    <field name="date_done" optional="hide"/>
    <field name="origin" optional="show"/>
    <field name="backorder_id" optional="hide"/>
    <field name="picking_type_id" optional="hide"/>
    <field name="state" optional="show"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.picking' AND type = 'list' AND name = 'stock.picking.list';

UPDATE ir_ui_view
SET arch = '<list string="Leads" default_order="create_date desc">
    <field name="name"/>
    <field name="partner_id" optional="hide"/>
    <field name="contact_name" optional="show"/>
    <field name="email_from" optional="show"/>
    <field name="phone" optional="hide"/>
    <field name="city" optional="hide"/>
    <field name="state_id" optional="hide"/>
    <field name="country_id" optional="hide"/>
    <field name="user_id" optional="show"/>
    <field name="team_id" optional="hide"/>
    <field name="expected_revenue" sum="Expected Revenue" optional="show"/>
    <field name="probability" avg="Avg. Probability" optional="hide"/>
    <field name="priority" widget="priority" optional="hide"/>
    <field name="date_deadline" optional="hide"/>
    <field name="stage_id" optional="show"/>
    <field name="lost_reason_id" optional="hide"/>
    <field name="source_id" optional="hide"/>
    <field name="medium_id" optional="hide"/>
    <field name="campaign_id" optional="hide"/>
    <field name="tag_ids" widget="many2many_tags" optional="hide"/>
    <field name="activity_ids" optional="hide"/>
    <field name="create_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.lead' AND type = 'list' AND name = 'crm.lead.list';

UPDATE ir_ui_view
SET arch = '<list string="Tasks">
    <field name="sequence" widget="handle" optional="hide"/>
    <field name="priority"/>
    <field name="state"/>
    <field name="name"/>
    <field name="project_id"/>
    <field name="partner_id" optional="hide"/>
    <field name="user_id" optional="show"/>
    <field name="stage_id" optional="show"/>
    <field name="date_deadline" optional="hide"/>
    <field name="allocated_hours" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'list' AND name = 'project.task.list';
