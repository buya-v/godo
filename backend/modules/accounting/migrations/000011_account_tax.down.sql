-- Reverses 000011: drops the junction and the tax table. The ir_model row is
-- left in place because BootstrapModuleModels may have created it
-- independently; dropping it would unregister a live model.
DELETE FROM ir_model_access WHERE name = 'account.tax internal user';
DROP TABLE IF EXISTS account_move_line_account_tax_rel;
DROP TABLE IF EXISTS account_tax;
