-- Reverses 000010: the served res.partner list and form arches no longer name
-- state_id, and a partner no longer carries a state relation. The legacy
-- `country` char and the country_id relation are untouched either way.
UPDATE ir_ui_view
SET arch = replace(arch, '<field name="state_id" optional="hide"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'list' AND name = 'Partners List'
  AND position('<field name="state_id"' in arch) > 0;

UPDATE ir_ui_view
SET arch = replace(arch, '<field name="state_id"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'res.partner' AND type = 'form' AND name = 'Partners Form'
  AND position('<field name="state_id"' in arch) > 0;

DROP INDEX IF EXISTS idx_res_partner_state_id;
ALTER TABLE res_partner DROP CONSTRAINT IF EXISTS res_partner_state_id_fkey;
ALTER TABLE res_partner DROP COLUMN IF EXISTS state_id;
