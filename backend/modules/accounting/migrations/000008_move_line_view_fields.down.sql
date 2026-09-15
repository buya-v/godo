-- Reverses 000008: restore the account.move.line list arch that showed the
-- move_id/account_id/balance columns by default.
UPDATE ir_ui_view
SET arch = '<list string="Journal Items">
    <field name="date"/>
    <field name="move_id"/>
    <field name="account_id"/>
    <field name="partner_id"/>
    <field name="name"/>
    <field name="debit"/>
    <field name="credit"/>
    <field name="balance"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move.line' AND type = 'list' AND name = 'account.move.line.list';
