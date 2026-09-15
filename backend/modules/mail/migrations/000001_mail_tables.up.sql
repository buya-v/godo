-- Mail Module Tables Migration

-- Create write_date trigger function (if not exists)
CREATE OR REPLACE FUNCTION update_write_date_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.write_date = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Mail Message Subtypes
CREATE TABLE IF NOT EXISTS mail_message_subtype (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    internal BOOLEAN DEFAULT false,
    "default" BOOLEAN DEFAULT false,
    sequence INTEGER DEFAULT 10,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_mail_message_subtype_name ON mail_message_subtype(name);
CREATE INDEX IF NOT EXISTS idx_mail_message_subtype_sequence ON mail_message_subtype(sequence);

DROP TRIGGER IF EXISTS trigger_mail_message_subtype_write_date ON mail_message_subtype;
CREATE TRIGGER trigger_mail_message_subtype_write_date
    BEFORE UPDATE ON mail_message_subtype
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Mail Messages
CREATE TABLE IF NOT EXISTS mail_message (
    id SERIAL PRIMARY KEY,
    model VARCHAR(255),
    res_id INTEGER,
    body TEXT,
    message_type VARCHAR(50) NOT NULL, -- email, comment, email_outgoing, notification, auto_comment, user_notification, sms, snailmail
    subtype_id INTEGER REFERENCES mail_message_subtype(id) ON DELETE SET NULL,
    author_id INTEGER REFERENCES res_partner(id) ON DELETE SET NULL,
    date TIMESTAMP WITH TIME ZONE,
    record_name VARCHAR(255),
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_mail_message_model_res_id ON mail_message(model, res_id);
CREATE INDEX IF NOT EXISTS idx_mail_message_subtype_id ON mail_message(subtype_id);
CREATE INDEX IF NOT EXISTS idx_mail_message_author_id ON mail_message(author_id);
CREATE INDEX IF NOT EXISTS idx_mail_message_date ON mail_message(date);

DROP TRIGGER IF EXISTS trigger_mail_message_write_date ON mail_message;
CREATE TRIGGER trigger_mail_message_write_date
    BEFORE UPDATE ON mail_message
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Mail Followers
CREATE TABLE IF NOT EXISTS mail_followers (
    id SERIAL PRIMARY KEY,
    res_model VARCHAR(255) NOT NULL,
    res_id INTEGER,
    partner_id INTEGER NOT NULL REFERENCES res_partner(id) ON DELETE CASCADE,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_mail_followers_res_model_res_id ON mail_followers(res_model, res_id);
CREATE INDEX IF NOT EXISTS idx_mail_followers_partner_id ON mail_followers(partner_id);

DROP TRIGGER IF EXISTS trigger_mail_followers_write_date ON mail_followers;
CREATE TRIGGER trigger_mail_followers_write_date
    BEFORE UPDATE ON mail_followers
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- Seed the reference subtypes (mail.mt_comment, mail.mt_note) and their xmlids.
INSERT INTO mail_message_subtype (name, description, internal, "default", sequence)
SELECT 'Discussions', NULL, false, true, 10
WHERE NOT EXISTS (SELECT 1 FROM mail_message_subtype WHERE name = 'Discussions');

INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mt_comment', 'mail.message.subtype', id
FROM mail_message_subtype
WHERE name = 'Discussions'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_message_subtype (name, description, internal, "default", sequence)
SELECT 'Note', NULL, true, false, 20
WHERE NOT EXISTS (SELECT 1 FROM mail_message_subtype WHERE name = 'Note');

INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mt_note', 'mail.message.subtype', id
FROM mail_message_subtype
WHERE name = 'Note'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;
