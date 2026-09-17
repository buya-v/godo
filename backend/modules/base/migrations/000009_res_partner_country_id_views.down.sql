-- Reverses 000009: the served res.partner arches no longer name country_id.
-- Migration 000008 removes the field itself; the legacy `country` char and all
-- other arch content are untouched either way.

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="country_id" optional="show"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="country_id"' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="country_id"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="country_id"' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="country_id"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'kanban' AND name = 'Partners Kanban'
  AND position('<field name="country_id"' in arch) > 0;
