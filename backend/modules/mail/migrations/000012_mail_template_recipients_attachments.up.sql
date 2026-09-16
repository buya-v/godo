-- MAIL-002i: mail.template recipient fields and attachments.
--
-- Measured on the pinned Odoo 18 reference (godo_ref_apps) with fields_get and
-- a ZQ7 probe:
--   partner_to     -> char,      string "To (Partners)",       store true
--   email_to       -> char,      string "To (Emails)",         store true
--   use_default_to -> boolean,   string "Default recipients",  store true
--   attachment_ids -> many2many, string "Attachments",         store true,
--                     relation ir.attachment
--
-- The reference stores partner_to and email_to as raw chars. partner_to holds a
-- comma-separated list of partner ids (measured: writing one partner stores
-- "23477", writing two stores "23477,23489"); it is rendered with the inline
-- engine and resolved to partner_ids only when an email is actually sent.
-- email_to is a comma-separated address list. use_default_to asks the send path
-- to fall back to the record's default recipients. godo has no outgoing mail
-- (mail.mail/MTA is an open user decision), so these fields store the template's
-- declared recipients and no delivery is attempted; message_post_with_source
-- records what partner_to would do rather than resolving it.
--
-- attachment_ids is stored through the reference's junction
-- email_template_attachment_rel(email_template_id, attachment_id): both columns
-- NOT NULL, PRIMARY KEY (email_template_id, attachment_id), each a foreign key
-- ON DELETE CASCADE into mail_template / ir_attachment, plus the reference's
-- reverse index (attachment_id, email_template_id). The reference declares no
-- column default for any of the three columns; godo stores use_default_to with a
-- false default so the boolean reads as false without a NULL-safe read.
--
-- Gated, not built here: reply_to, scheduled_date, auto_delete, mail_server_id
-- and report_template_ids all depend on sending mail or on QWeb reports, both
-- open user decisions.

ALTER TABLE mail_template ADD COLUMN IF NOT EXISTS partner_to VARCHAR(255);
ALTER TABLE mail_template ADD COLUMN IF NOT EXISTS email_to VARCHAR(255);
ALTER TABLE mail_template ADD COLUMN IF NOT EXISTS use_default_to BOOLEAN DEFAULT false;

CREATE TABLE IF NOT EXISTS email_template_attachment_rel (
    email_template_id INTEGER NOT NULL REFERENCES mail_template(id) ON DELETE CASCADE,
    attachment_id INTEGER NOT NULL REFERENCES ir_attachment(id) ON DELETE CASCADE,
    PRIMARY KEY (email_template_id, attachment_id)
);

CREATE INDEX IF NOT EXISTS email_template_attachment_rel_attachment_id_email_template_id_idx
    ON email_template_attachment_rel(attachment_id, email_template_id);

COMMENT ON TABLE email_template_attachment_rel IS
    'MAIL-002i: mail.template.attachment_ids junction, as the reference stores it.';
