-- MAIL-001b rollback: drop the mail.message.attachment_ids junction.
DROP TABLE IF EXISTS message_attachment_rel;
