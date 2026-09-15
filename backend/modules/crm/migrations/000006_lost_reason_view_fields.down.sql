-- Reverses 000006: restore the crm.lost.reason list arch that showed active by
-- default.
UPDATE ir_ui_view
SET arch = '<list string="Lost Reasons">
    <field name="name"/>
    <field name="active"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.lost.reason' AND type = 'list' AND name = 'crm.lost.reason.list';
