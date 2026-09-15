-- MAIL-001g: base.group_user access to the mail models.
--
-- Measured on the pinned reference (godo_ref_apps) on 2026-09-15, base.group_user
-- carries an ir.model.access row on each mail model:
--
--   mail.message.user          read + write + create + unlink
--   mail.followers.user        read
--   mail.message.subtype.user  read
--
-- godo shipped only the admin (access_mail.*_admin, full rights) row, so a
-- non-admin internal user could neither read a record's messages nor post one.
-- The document-level half of the reference's contract (read on the document to
-- read its messages, write on the document to message_post/message_subscribe)
-- is enforced in internal/models/mail_methods.go; these rows carry the model
-- ACL that lets a base.group_user reach the mail models at all.
--
-- The group and model are resolved by name so no ids are pinned, and each row
-- is inserted only when absent, so re-running the migration is a no-op.
INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'mail.message.user', m.id, g.id, true, true, true, true, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.message' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.message.user');

INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'mail.followers.user', m.id, g.id, true, false, false, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.followers' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.followers.user');

INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'mail.message.subtype.user', m.id, g.id, true, false, false, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.message.subtype' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.message.subtype.user');
