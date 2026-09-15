-- Reverses 000003: without the base.group_user rows a non-admin internal user
-- again has neither read nor write on the mail models.
DELETE FROM ir_model_access
WHERE name IN ('mail.message.user', 'mail.followers.user', 'mail.message.subtype.user');
