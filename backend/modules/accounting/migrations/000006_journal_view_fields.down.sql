-- Reverses 000006: restore the account.journal list arch and remove the search
-- view 000006 / the module view XML added.
DELETE FROM ir_model_data
WHERE model = 'ir.ui.view'
  AND res_id IN (
      SELECT id FROM ir_ui_view
      WHERE model = 'account.journal'
        AND type = 'search'
        AND name = 'account.journal.search'
  );

DELETE FROM ir_ui_view
WHERE model = 'account.journal'
  AND type = 'search'
  AND name = 'account.journal.search';

UPDATE ir_ui_view
SET arch = '<list string="Journals">
    <field name="name"/>
    <field name="code"/>
    <field name="type"/>
    <field name="default_account_id"/>
    <field name="company_id"/>
    <field name="active"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.journal' AND type = 'list' AND name = 'account.journal.list';
