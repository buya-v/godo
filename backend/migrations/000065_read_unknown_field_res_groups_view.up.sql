-- ORM-002d: a read now refuses a projection that names a field the model does
-- not declare (builtins.ValueError, matching the pinned reference). The
-- res.groups list view "Groups List" still named category_id, which the
-- res.groups registry does not declare, so an arch-derived strict read would
-- refuse the view. Remove the field from the stored arch.
--
-- Why removal and not declaration: the comodel ir.module.category does not
-- exist in godo (no NewModel, no table), so declaring res.groups.category_id
-- as a many2one would point at a missing table. The res_groups.category_id
-- column itself is an orphan from an old migration; it is left in place and
-- recorded as a separate gap rather than dropped here.
UPDATE ir_ui_view
   SET arch = regexp_replace(arch, E'[ \t]*<field name="category_id" optional="show"/>\n', '', 'g'),
       write_date = CURRENT_TIMESTAMP
 WHERE model = 'res.groups' AND name = 'Groups List' AND arch LIKE '%category_id%';
