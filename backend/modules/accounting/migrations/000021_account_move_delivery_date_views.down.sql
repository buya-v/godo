-- Reverses 000021: the served account.move form no longer names
-- delivery_date. Migration 000020 removes the column itself; every other arch
-- content is untouched either way.
UPDATE ir_ui_view
SET arch = replace(arch, '<field name="delivery_date"/>', ''),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'account.move' AND type = 'form'
  AND position('<field name="delivery_date"' in arch) > 0;
