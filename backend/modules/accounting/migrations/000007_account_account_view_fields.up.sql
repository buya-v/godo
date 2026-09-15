-- VIEW-001 slice 4: account.account's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns.
--
-- The differential fixture (view_arch_account_tag_lost_reason_stage_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's account.account list shows
-- code/name/reconcile by default; godo additionally showed its user_type_id,
-- internal_type and company_id extensions. They are optional-hidden here so the
-- default columns match the reference while the fields stay available.
--
-- Only the gap is closed. Fields the reference declares that godo does not
-- register (account_type, currency_id, tag_ids, tax_ids, ...) are deliberately
-- not invented, and the reference's conditional reconcile/non_trade columns are
-- not replicated (godo does not evaluate column visibility expressions). The
-- list row is seeded by this module, so it is updated by its exact seeded name
-- and the module view XML is updated alongside this migration for fresh
-- installs.

UPDATE ir_ui_view
SET arch = '<list string="Chart of Accounts">
    <field name="code"/>
    <field name="name"/>
    <field name="user_type_id" optional="hide"/>
    <field name="internal_type" optional="hide"/>
    <field name="reconcile"/>
    <field name="company_id" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list';
