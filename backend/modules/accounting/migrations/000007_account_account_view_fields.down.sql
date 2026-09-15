-- Reverses 000007: restore the account.account list arch that showed the
-- user_type_id/internal_type/company_id columns by default.
UPDATE ir_ui_view
SET arch = '<list string="Chart of Accounts">
    <field name="code"/>
    <field name="name"/>
    <field name="user_type_id"/>
    <field name="internal_type"/>
    <field name="reconcile"/>
    <field name="company_id"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.account' AND type = 'list' AND name = 'account.account.list';
