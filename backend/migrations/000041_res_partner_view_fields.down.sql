DELETE FROM ir_ui_view
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form';

DELETE FROM ir_ui_view
WHERE model = 'res.partner' AND type = 'search' AND name = 'Partners Search';

UPDATE ir_ui_view
SET arch = '
<list>
    <field name="name"/>
    <field name="email"/>
    <field name="phone" optional="show"/>
    <field name="city" optional="show"/>
    <field name="country" optional="hide"/>
    <field name="is_company" optional="show"/>
    <field name="active" optional="hide"/>
    <field name="create_date" optional="hide"/>
    <field name="write_date" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List';
