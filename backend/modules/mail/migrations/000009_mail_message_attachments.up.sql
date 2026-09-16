-- MAIL-001b: mail.message.attachment_ids (many2many ir.attachment).
--
-- Measured on the pinned reference (godo_ref_apps):
--   mail.message.attachment_ids -> ir.attachment, type many2many, store true,
--   string "Attachments"; the junction the reference stores through is
--   message_attachment_rel(message_id, attachment_id), both columns NOT NULL,
--   PRIMARY KEY (message_id, attachment_id), each a foreign key ON DELETE
--   CASCADE into mail_message / ir_attachment, plus the reverse index
--   (attachment_id, message_id). The declaration lives in
--   modules/mail/models/mail_models.go; this migration creates exactly that
--   table so the ORM read path and message_post link through it.
CREATE TABLE IF NOT EXISTS message_attachment_rel (
    message_id INTEGER NOT NULL REFERENCES mail_message(id) ON DELETE CASCADE,
    attachment_id INTEGER NOT NULL REFERENCES ir_attachment(id) ON DELETE CASCADE,
    PRIMARY KEY (message_id, attachment_id)
);

CREATE INDEX IF NOT EXISTS message_attachment_rel_attachment_id_message_id_idx
    ON message_attachment_rel(attachment_id, message_id);

COMMENT ON TABLE message_attachment_rel IS
    'MAIL-001b: mail.message.attachment_ids junction, as the reference stores it.';
