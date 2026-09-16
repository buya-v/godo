-- MAIL-002h: the reference's Mail Template Editor group.
--
-- Measured on the pinned Odoo 18 reference (godo_ref_apps): mail.template
-- carries three ir.model.access rows -- base.group_user ('mail.template'),
-- mail.group_mail_template_editor ('mail.template_editor') and base.group_system
-- ('mail.template_system') -- and all three grant read/write/create/unlink.
-- The restriction a plain internal user sees is a record rule, not an ACL:
-- 'Employees can only modify templates they have created or been assigned'
-- (mail.template, groups base.group_user, perm_write/create/unlink only) refuses
-- the write/unlink of a template the user did not create and does not own, while
-- 'Mail Template Editors - Edit All Templates' (groups
-- mail.group_mail_template_editor and base.group_system) lets the editor group
-- edit everyone's templates. godo has no per-operation record rules, so the same
-- policy is expressed at the ACL layer: base.group_user keeps read, and
-- create/write/unlink move to the template-editor group added here. The
-- reference's xmlid is seeded so the group is owned by this module; godo exposes
-- no ir.model.data over RPC, so the ACL differential resolves godo's group from
-- the 'mail.template.editor' ACL row instead.
--
-- The group itself is seed-only: godo seeds no group whose name matches
-- 'Template', and no user is added to it here, so no existing user gains rights.
-- The 000007 comment claiming the reference grants base.group_user full rights
-- on mail.template is corrected by this migration; only the read bit survives.

INSERT INTO res_groups (name, comment, create_date, write_date)
SELECT 'Mail Template Editor', 'Can create and edit mail templates', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM res_groups WHERE name = 'Mail Template Editor');

INSERT INTO ir_model_data (module, name, model, res_id, create_date)
SELECT 'mail', 'group_mail_template_editor', 'res.groups', g.id, NOW()
FROM res_groups g
WHERE g.name = 'Mail Template Editor'
  AND NOT EXISTS (
    SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'group_mail_template_editor'
  );

-- base.group_user keeps read on mail.template; create/write/unlink move to the
-- editor group below, which is how godo expresses the reference's
-- base.group_user record rule.
UPDATE ir_model_access
SET perm_write = false, perm_create = false, perm_unlink = false, write_date = NOW()
WHERE name = 'mail.template.user';

-- The editor group may create, edit and delete every template, the reference's
-- 'Mail Template Editors - Edit All Templates' rule.
INSERT INTO ir_model_access (
	name, model_id, group_id,
	perm_read, perm_write, perm_create, perm_unlink,
	active, create_date, write_date
)
SELECT 'mail.template.editor', m.id, g.id, true, true, true, true, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.template' AND g.name = 'Mail Template Editor'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.template.editor');
