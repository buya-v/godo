-- VIEW-001 slice 3: account.journal's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns in the same order, and it must
-- serve a search arch.
--
-- The differential fixture (view_arch_crm_team_journal_warehouse_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's journal list shows
-- name/type/code/default_account_id by default and hides active and company_id;
-- godo showed all six columns in a different order. The reference's journal
-- search registers only name, which godo registers too, so godo serves it.
--
-- Only gaps are filled. Fields the reference declares that godo does not
-- register (autocheck_on_post, currency_id, journal_group_ids, sequence, the
-- alias/payment fields) are deliberately not invented, and the reference's
-- registered-hidden company_id stays hidden. The list row is seeded by this
-- module, so it is updated by its exact seeded name and the module view XML is
-- updated alongside this migration for fresh installs; the search row is
-- seeded by the module view XML and updated here when the row already exists.

UPDATE ir_ui_view
SET arch = '<list string="Journals">
    <field name="name"/>
    <field name="type"/>
    <field name="code" optional="show"/>
    <field name="default_account_id" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="company_id" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.journal' AND type = 'list' AND name = 'account.journal.list';

UPDATE ir_ui_view
SET arch = '<search string="Journals">
    <field name="name"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.journal' AND type = 'search' AND name = 'account.journal.search';
