-- Reverse 000065: put the category_id field back into the res.groups list
-- view arch. The orphaned res_groups.category_id column was never dropped, so
-- the field can be restored.
UPDATE ir_ui_view
   SET arch = replace(arch, E'    <field name="name"/>\n', E'    <field name="name"/>\n    <field name="category_id" optional="show"/>\n'),
       write_date = CURRENT_TIMESTAMP
 WHERE model = 'res.groups' AND name = 'Groups List' AND arch NOT LIKE '%category_id%';
