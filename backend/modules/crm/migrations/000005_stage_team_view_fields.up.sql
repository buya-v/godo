-- VIEW-001 slice 3: crm.stage and crm.team's served arches must show every
-- registered field the pinned Odoo 18 reference view also shows, and a list
-- must show the reference's default-visible columns in the same order.
--
-- The differential fixture (view_arch_crm_team_journal_warehouse_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. godo's crm.stage list showed is_won as an
-- optional-hidden column although the reference shows it by default and in a
-- different position, and neither crm.stage nor crm.team had a search arch
-- although the reference registers every field their search views use.
--
-- Only gaps are filled. Fields the reference declares that godo does not
-- register (crm.stage team_count, crm.team alias_id and the assignment/alias
-- fields) are deliberately not invented, and the reference's registered-hidden
-- fields are left hidden. The list rows are seeded by this module, so they are
-- updated by their exact seeded names and the module view XML is updated
-- alongside this migration for fresh installs; the search rows are seeded by
-- the module view XML and updated here when the row already exists.

UPDATE ir_ui_view
SET arch = '<list string="Stages" default_order="sequence">
    <field name="sequence" widget="handle"/>
    <field name="name"/>
    <field name="is_won" optional="show"/>
    <field name="team_id" optional="show"/>
    <field name="fold" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.stage' AND type = 'list' AND name = 'crm.stage.list';

UPDATE ir_ui_view
SET arch = '<search string="Stages">
    <field name="name"/>
    <field name="sequence"/>
    <field name="is_won"/>
    <field name="team_id"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.stage' AND type = 'search' AND name = 'crm.stage.search';

UPDATE ir_ui_view
SET arch = '<search string="Sales Teams">
    <field name="member_ids"/>
    <field name="name"/>
    <field name="user_id"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.team' AND type = 'search' AND name = 'crm.team.search';
