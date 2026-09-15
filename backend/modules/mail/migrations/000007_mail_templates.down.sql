-- MAIL-002d down migration: remove mail.template and mail_message.subject.
DELETE FROM ir_model_access WHERE name = 'mail.template.user';
DELETE FROM ir_model WHERE model = 'mail.template';
DROP TABLE IF EXISTS mail_template;
ALTER TABLE mail_message DROP COLUMN IF EXISTS subject;
