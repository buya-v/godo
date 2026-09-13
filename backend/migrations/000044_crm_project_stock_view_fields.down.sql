-- Revert VIEW-001 crm.lead/project.task/stock.picking gap fill. The rows
-- inserted under an explicit name are removed; the crm/project module rows
-- updated by name are restored to the arch the module seeded.

DELETE FROM ir_ui_view
WHERE model = 'crm.lead' AND type = 'search' AND name = 'crm.lead.search';

DELETE FROM ir_ui_view
WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search';

DELETE FROM ir_ui_view
WHERE model = 'stock.picking' AND type = 'list' AND name = 'stock.picking.list';

DELETE FROM ir_ui_view
WHERE model = 'stock.picking' AND type = 'form' AND name = 'stock.picking.form';

DELETE FROM ir_ui_view
WHERE model = 'stock.picking' AND type = 'search' AND name = 'stock.picking.search';

UPDATE ir_ui_view
SET arch = '<list string="Leads" default_order="create_date desc">
    <field name="name"/>
    <field name="contact_name" optional="show"/>
    <field name="email_from" optional="show"/>
    <field name="phone" optional="hide"/>
    <field name="stage_id"/>
    <field name="user_id" optional="show"/>
    <field name="team_id" optional="hide"/>
    <field name="expected_revenue" sum="Expected Revenue" optional="show"/>
    <field name="probability" avg="Avg. Probability" optional="hide"/>
    <field name="priority" widget="priority" optional="hide"/>
    <field name="date_deadline" optional="show"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.lead' AND type = 'list' AND name = 'crm.lead.list';

UPDATE ir_ui_view
SET arch = '<form string="Lead/Opportunity">
    <header>
        <field name="stage_id" widget="statusbar"/>
    </header>
    <sheet>
        <group>
            <group string="Lead Information">
                <field name="name"/>
                <field name="probability"/>
                <field name="expected_revenue"/>
                <field name="date_deadline"/>
                <field name="priority" widget="priority"/>
                <field name="tag_ids" widget="many2many_tags"/>
            </group>
            <group string="Contact Information">
                <field name="partner_id"/>
                <field name="contact_name"/>
                <field name="email_from"/>
                <field name="phone"/>
                <field name="mobile"/>
                <field name="website"/>
            </group>
        </group>
        <group>
            <group string="Assignment">
                <field name="user_id"/>
                <field name="team_id"/>
                <field name="company_id"/>
            </group>
            <group string="Address">
                <field name="street"/>
                <field name="city"/>
                <field name="state_id"/>
                <field name="zip"/>
                <field name="country_id"/>
            </group>
        </group>
        <group>
            <group string="Marketing">
                <field name="source_id"/>
                <field name="medium_id"/>
                <field name="campaign_id"/>
                <field name="referred"/>
            </group>
        </group>
        <notebook>
            <page string="Notes">
                <field name="description"/>
            </page>
            <page string="Activities">
                <field name="activity_ids"/>
            </page>
        </notebook>
    </sheet>
</form>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.lead' AND type = 'form' AND name = 'crm.lead.form';

UPDATE ir_ui_view
SET arch = '<list string="Tasks">
    <field name="sequence" widget="handle"/>
    <field name="priority"/>
    <field name="name"/>
    <field name="project_id"/>
    <field name="user_id"/>
    <field name="stage_id"/>
    <field name="date_deadline"/>
    <field name="allocated_hours"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'list' AND name = 'project.task.list';
