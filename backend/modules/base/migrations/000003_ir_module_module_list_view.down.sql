-- Reverses 000003: godo served no ir.module.module view before this migration,
-- so removing the seeded list row restores that state. The form and search views
-- were never created (their absence is recorded by the differential fixture).
DELETE FROM ir_ui_view
WHERE model = 'ir.module.module' AND type = 'list' AND name = 'ir.module.module.list';
