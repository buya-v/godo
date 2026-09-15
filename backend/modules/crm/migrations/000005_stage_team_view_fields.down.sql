-- Reverses 000005: restore the crm.stage list arch and remove the search views
-- 000005 / the module view XML added.
DELETE FROM ir_model_data
WHERE model = 'ir.ui.view'
  AND res_id IN (
      SELECT id FROM ir_ui_view
      WHERE model IN ('crm.stage', 'crm.team')
        AND type = 'search'
        AND name IN ('crm.stage.search', 'crm.team.search')
  );

DELETE FROM ir_ui_view
WHERE model IN ('crm.stage', 'crm.team')
  AND type = 'search'
  AND name IN ('crm.stage.search', 'crm.team.search');

UPDATE ir_ui_view
SET arch = '<list string="Stages" default_order="sequence">
    <field name="sequence" widget="handle"/>
    <field name="name"/>
    <field name="team_id" optional="show"/>
    <field name="fold" optional="hide"/>
    <field name="is_won" optional="hide"/>
</list>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'crm.stage' AND type = 'list' AND name = 'crm.stage.list';
