-- Restore the list arches from before 000045: the arches seeded by migration
-- 000016/000041 (res.partner), 000042 + 000043 (sale.order, product.product)
-- and the crm/project module view XML (crm.lead, project.task).
UPDATE ir_ui_view
SET arch = '<list>
    <field name="name"/>
    <field name="display_name"/>
    <field name="email" optional="show"/>
    <field name="phone" optional="show"/>
    <field name="city" optional="show"/>
    <field name="country" optional="hide"/>
    <field name="company_id" optional="show"/>
    <field name="is_company" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List';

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

UPDATE ir_ui_view
SET arch = '<list string="Products" default_order="name">
    <field name="name"/>
    <field name="default_code" optional="show"/>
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

-- The corrected 000044 stock.picking arch, unchanged by 000045.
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
    <field name="stage_id"/>
    <field name="user_id" optional="show"/>
    <field name="team_id" optional="hide"/>
    <field name="expected_revenue" sum="Expected Revenue" optional="show"/>
    <field name="probability" avg="Avg. Probability" optional="hide"/>
    <field name="priority" widget="priority" optional="hide"/>
    <field name="date_deadline" optional="show"/>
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
    <field name="sequence" widget="handle"/>
    <field name="priority"/>
    <field name="state"/>
    <field name="name"/>
    <field name="project_id"/>
    <field name="partner_id" optional="hide"/>
    <field name="user_id"/>
    <field name="stage_id"/>
    <field name="date_deadline"/>
    <field name="allocated_hours"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'list' AND name = 'project.task.list';
