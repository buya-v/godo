-- REF-001d follow-up: the served res.partner arches must name country_id now
-- that migration 000008 registers it.
--
-- VIEW-001 requires every field the pinned Odoo 18 reference view shows that
-- godo also registers to appear in godo's arch, and the reference list shows
-- country_id by default. The list/form/kanban rows are owned by the core
-- migrations (000016/000041/000045/000051/000052) and modules/base migration
-- 000005, none of which know country_id, so this inserts the field into the
-- same rows they maintain by name. A different res.partner view another module
-- or user added is left alone.
--
-- Only the new relation is added: the legacy plain `country` char stays exactly
-- where it is in every arch, and how the two fields relate is not this item's
-- job. The reference's form also shows country_id in its Address group; the
-- list is pinned by default-visible column order, so country_id must sit
-- between city and company_id.

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="city" optional="show"/>',
        '<field name="city" optional="show"/><field name="country_id" optional="show"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="country_id"' in arch) = 0
  AND position('<field name="city" optional="show"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="city"/>',
        '<field name="city"/><field name="country_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="country_id"' in arch) = 0
  AND position('<field name="city"/>' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch,
        '<field name="country"/>',
        '<field name="country"/><field name="country_id"/>'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban'
  AND position('<field name="country_id"' in arch) = 0
  AND position('<field name="country"/>' in arch) > 0;
