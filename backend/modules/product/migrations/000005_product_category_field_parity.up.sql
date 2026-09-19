-- REF-001f: close product.category's field divergence against the pinned
-- Odoo 18 reference. fields_get on godo_ref_apps returns no `active` and no
-- `description` on product.category -- it carries name, parent_id,
-- complete_name and the audit columns, all of which godo already declares.
-- godo alone declared the two now-removed fields.
--
-- Measured before dropping (2026-09-19): godo_oh holds exactly one
-- product_category row ('All') with active = true and description IS NULL, so
-- neither column carries data that is not re-derivable, and nothing is
-- archived. (Had any category carried a description or been archived, the
-- divergence would have been recorded instead of discarded.)
--
-- `active` is dropped only after checking that nothing godo serves depends on
-- it: no stored ir_ui_view or ir_actions_act_window names product.category, and
-- godo's category lookup (frontend ProductForm.loadCategories) sends domain []
-- with no active term, so the registry's implicit active_test never filtered
-- the categories it returned. Dropping the field therefore changes nothing
-- served today; it only removes an archive state the reference does not model.
--
-- IF EXISTS guards fresh databases, where 000001 creates the columns before
-- this migration runs on the same install.

ALTER TABLE product_category DROP COLUMN IF EXISTS description;
ALTER TABLE product_category DROP COLUMN IF EXISTS active;

-- Stored arches: no view on godo's databases names either column (measured
-- above), but rewrite any that did so an existing database never serves an
-- arch pointing at a dropped column -- the same defensive rewrite migration
-- 000011 performs for project. The product module's own category list view
-- (data/views.xml) names only name/parent_id/complete_name.
UPDATE ir_ui_view
SET arch = regexp_replace(arch, '<field[^>]*name="active"[^>]*/?>', '', 'g'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'product.category' AND arch LIKE '%name="active"%';

UPDATE ir_ui_view
SET arch = regexp_replace(arch, '<field[^>]*name="description"[^>]*/?>', '', 'g'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'product.category' AND arch LIKE '%name="description"%';
