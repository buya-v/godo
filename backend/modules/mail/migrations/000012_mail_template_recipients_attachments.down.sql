-- MAIL-002i down migration: remove the mail.template recipient columns and the
-- attachment junction added by 000012_mail_template_recipients_attachments.up.sql.
DROP TABLE IF EXISTS email_template_attachment_rel;
ALTER TABLE mail_template DROP COLUMN IF EXISTS use_default_to;
ALTER TABLE mail_template DROP COLUMN IF EXISTS email_to;
ALTER TABLE mail_template DROP COLUMN IF EXISTS partner_to;
