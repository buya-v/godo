-- VIEW-001 slice 5: account.move.line's served list arch must show the pinned
-- Odoo 18 reference's default-visible columns.
--
-- The differential fixture (view_arch_move_line_location_move_quant_differential_test.go)
-- compares the reference's list/form/search arch (get_views) against godo's
-- GET /api/v1/views/<model>/<type>. The reference's account.move.line list shows
-- date/partner_id/name/debit/credit by default and declares move_id/company_id
-- via column_invisible and product_id/balance optional="hide"; godo additionally
-- showed its move_id, account_id and balance columns by default. move_id,
-- account_id and balance are optional-hidden here so the default columns match
-- the reference while the fields stay available.
--
-- Only the gap is closed. Fields the reference declares that godo does not
-- register (account_type, amount_currency, date_maturity, currency_id,
-- journal_id, matching_number, move_name, ref, sequence, tax_ids, tax_tag_ids,
-- ...) are deliberately not invented, and the reference's conditional columns
-- are not replicated (godo does not evaluate column visibility expressions).
-- The list row is seeded by this module, so it is updated by its exact seeded
-- name and the module view XML is updated alongside this migration for fresh
-- installs.

UPDATE ir_ui_view
SET arch = '<list string="Journal Items">
    <field name="date"/>
    <field name="move_id" optional="hide"/>
    <field name="account_id" optional="hide"/>
    <field name="partner_id"/>
    <field name="name"/>
    <field name="debit"/>
    <field name="credit"/>
    <field name="balance" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'list' AND name = 'account.move.line.list';
