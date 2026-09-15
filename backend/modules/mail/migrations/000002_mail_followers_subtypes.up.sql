-- MAIL-001e: mail.followers.subtype_ids (many2many mail.message.subtype).
--
-- The reference's mail.followers.subtype_ids is a many2many to
-- mail.message.subtype; a follower added without explicit subtypes subscribes
-- to the default (non-internal) subtypes. godo had no place to store that link,
-- so the Discussions subtype (mail.mt_comment) the reference stamps on the
-- creator's follower could not be recorded.
CREATE TABLE IF NOT EXISTS mail_followers_mail_message_subtype_rel (
    mail_followers_id INTEGER NOT NULL REFERENCES mail_followers(id) ON DELETE CASCADE,
    mail_message_subtype_id INTEGER NOT NULL REFERENCES mail_message_subtype(id) ON DELETE CASCADE,
    PRIMARY KEY (mail_followers_id, mail_message_subtype_id)
);

CREATE INDEX IF NOT EXISTS idx_mail_followers_subtype_subtype
    ON mail_followers_mail_message_subtype_rel(mail_message_subtype_id);
