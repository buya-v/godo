-- MAIL-002h down migration: remove the Mail Template Editor group and restore
-- base.group_user's former full mail.template rights.

DELETE FROM ir_model_access WHERE name = 'mail.template.editor';

-- Remove exactly the group this migration seeded, matched through its xmlid
-- (res_groups_users_rel rows cascade with the group), then clear the xmlid.
DELETE FROM res_groups
WHERE id IN (
	SELECT res_id FROM ir_model_data
	WHERE module = 'mail' AND name = 'group_mail_template_editor'
);

DELETE FROM ir_model_data WHERE module = 'mail' AND name = 'group_mail_template_editor';

UPDATE ir_model_access
SET perm_write = true, perm_create = true, perm_unlink = true, write_date = NOW()
WHERE name = 'mail.template.user';
