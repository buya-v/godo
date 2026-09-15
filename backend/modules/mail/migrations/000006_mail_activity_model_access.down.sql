-- Reverses 000006: removes the base.group_user access rows it added. The
-- ir_model rows are left in place because BootstrapModuleModels may have
-- created them independently; dropping them would unregister a live model.
DELETE FROM ir_model_access WHERE name IN ('mail.activity.user', 'mail.activity.type.user');
