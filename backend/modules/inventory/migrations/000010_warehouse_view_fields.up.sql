-- VIEW-001 slice 3: stock.warehouse's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns in the same order, and it must
-- serve a search arch.
--
-- The differential fixture (view_arch_crm_team_journal_warehouse_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's warehouse list shows
-- name/partner_id by default (its active column is statically hidden and its
-- sequence handle is unregistered); godo showed code/company_id/active instead
-- and omitted partner_id entirely. The reference's warehouse search registers
-- only name, which godo registers too, so godo serves it.
--
-- Only gaps are filled. Fields the reference declares that godo does not
-- register (sequence) are deliberately not invented, and the reference's
-- registered-hidden active/company_id stay hidden. The list row is seeded by
-- this module, so it is updated by its exact seeded name and the module view
-- XML is updated alongside this migration for fresh installs; the search row is
-- seeded by the module view XML and updated here when the row already exists.

UPDATE ir_ui_view
SET arch = '<list string="Warehouses">
    <field name="name"/>
    <field name="partner_id"/>
    <field name="code" optional="hide"/>
    <field name="company_id" optional="hide"/>
    <field name="active" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.warehouse' AND type = 'list' AND name = 'stock.warehouse.list';

UPDATE ir_ui_view
SET arch = '<search string="Warehouses">
    <field name="name"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'stock.warehouse' AND type = 'search' AND name = 'stock.warehouse.search';
