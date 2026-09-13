-- VIEW-001: crm.lead, project.task and stock.picking's served arches must show
-- every registered field the pinned Odoo 18 reference view also shows.
--
-- The differential fixture (view_arch_crm_project_stock_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. godo was missing registered reference
-- fields: crm.lead's list lacked partner_id/city/state_id/country_id/
-- lost_reason_id/source_id/medium_id/campaign_id/tag_ids/activity_ids/
-- create_date, its form lacked date_open/date_closed/day_open/day_close/
-- lost_reason_id, and it had no search arch; project.task's list lacked
-- partner_id/state and it had no search arch; stock.picking had no arch at all,
-- so its list/form/search were unreachable.
--
-- Only gaps are filled here. Fields the reference shows that godo does not
-- register (crm.lead <field name="type">/referred generation renames, ...),
-- REF-001 generation renames, and values godo has no column for are
-- deliberately not invented. crm.lead and project.task list/form rows come from
-- the crm and project modules, so they are updated by name (their exact seeded
-- names) and the module XML is updated alongside this migration for fresh
-- installs; list columns carry the reference's optional attributes and order
-- (get_views), so a column the reference hides by default is hidden here too;
-- the search rows and every stock.picking row are inserted under
-- explicit names only when absent, and have no module XML counterpart because
-- crm/project do not seed them and the inventory module seeds no picking views.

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
                <field name="lost_reason_id"/>
            </group>
            <group string="Dates">
                <field name="date_open"/>
                <field name="date_closed"/>
                <field name="day_open"/>
                <field name="day_close"/>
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

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'crm.lead', 'search', 'crm.lead.search',
'<search string="Search Leads">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="tag_ids"/>
    <field name="user_id"/>
    <field name="team_id"/>
    <field name="stage_id"/>
    <field name="country_id"/>
    <field name="city"/>
</search>', 20, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'crm.lead' AND type = 'search' AND name = 'crm.lead.search'
);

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

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'project.task', 'search', 'project.task.search',
'<search string="Tasks">
    <field name="name"/>
    <field name="stage_id"/>
    <field name="project_id"/>
    <field name="partner_id"/>
</search>', 20, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'stock.picking', 'list', 'stock.picking.list',
'<list string="Transfers" default_order="scheduled_date desc">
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
</list>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'stock.picking' AND type = 'list' AND name = 'stock.picking.list'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'stock.picking', 'form', 'stock.picking.form',
'<form string="Transfer">
    <header>
        <field name="state" widget="statusbar" statusbar_visible="draft,assigned,confirmed,done"/>
    </header>
    <sheet>
        <group>
            <group string="Transfer Information">
                <field name="name"/>
                <field name="origin"/>
                <field name="partner_id"/>
                <field name="picking_type_id"/>
            </group>
            <group string="Schedule">
                <field name="backorder_id"/>
                <field name="scheduled_date"/>
                <field name="date_deadline"/>
                <field name="date_done"/>
                <field name="priority"/>
                <field name="user_id"/>
            </group>
        </group>
        <group string="Notes">
            <field name="note"/>
        </group>
    </sheet>
</form>', 10, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'stock.picking' AND type = 'form' AND name = 'stock.picking.form'
);

INSERT INTO ir_ui_view (model, type, name, arch, priority, active, create_date, write_date)
SELECT 'stock.picking', 'search', 'stock.picking.search',
'<search string="Transfers">
    <field name="name"/>
    <field name="origin"/>
    <field name="partner_id"/>
    <field name="picking_type_id"/>
</search>', 20, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
WHERE NOT EXISTS (
    SELECT 1 FROM ir_ui_view
    WHERE model = 'stock.picking' AND type = 'search' AND name = 'stock.picking.search'
);
