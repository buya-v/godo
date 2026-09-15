-- MAIL-002a: mail.activity.type and mail.activity tables, the reference's
-- default activity types and base.group_user access.
--
-- Measured on the pinned reference (godo_ref_apps) on 2026-09-15. The reference
-- attaches a mail.activity to any mail.thread record through res_model/res_id,
-- types it with mail.activity.type, and its default types carry the xmlids
-- mail.mail_activity_data_email / _call / _meeting / _todo / _upload_document /
-- _warning (name, icon, sequence, category, delay_count of each match the
-- reference's mail/data/mail_activity_data.xml; Exception is seeded inactive).
-- Module-specific types the reference's other modules add (for example sale's
-- res_model='sale.order' "Order Upsell") are not seeded here.
--
-- Only the columns godo can store are created. The reference's computed/related
-- fields (state, display_name, res_model_id, icon relation, delay_label,
-- mail_template_ids, attachment_ids, calendar_event_id and the chaining fields)
-- and the activity views/reminders/calendar/plans are deliberately not built.

CREATE TABLE IF NOT EXISTS mail_activity_type (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    summary VARCHAR(255),
    icon VARCHAR(255),
    decoration_type VARCHAR(50),
    sequence INTEGER DEFAULT 10,
    category VARCHAR(50) DEFAULT 'default',
    res_model VARCHAR(255),
    default_note TEXT,
    default_user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    delay_count INTEGER DEFAULT 0,
    delay_unit VARCHAR(20) NOT NULL DEFAULT 'days',
    delay_from VARCHAR(50) NOT NULL DEFAULT 'previous_activity',
    keep_done BOOLEAN NOT NULL DEFAULT false,
    active BOOLEAN NOT NULL DEFAULT true,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_mail_activity_type_sequence ON mail_activity_type(sequence);
CREATE INDEX IF NOT EXISTS idx_mail_activity_type_res_model ON mail_activity_type(res_model);

DROP TRIGGER IF EXISTS trigger_mail_activity_type_write_date ON mail_activity_type;
CREATE TRIGGER trigger_mail_activity_type_write_date
    BEFORE UPDATE ON mail_activity_type
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

CREATE TABLE IF NOT EXISTS mail_activity (
    id SERIAL PRIMARY KEY,
    res_model VARCHAR(255),
    res_id INTEGER,
    activity_type_id INTEGER REFERENCES mail_activity_type(id) ON DELETE SET NULL,
    summary VARCHAR(255),
    note TEXT,
    date_deadline DATE NOT NULL,
    date_done DATE,
    user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    active BOOLEAN NOT NULL DEFAULT true,
    create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_mail_activity_res_model_res_id ON mail_activity(res_model, res_id);
CREATE INDEX IF NOT EXISTS idx_mail_activity_activity_type_id ON mail_activity(activity_type_id);
CREATE INDEX IF NOT EXISTS idx_mail_activity_user_id ON mail_activity(user_id);
CREATE INDEX IF NOT EXISTS idx_mail_activity_date_deadline ON mail_activity(date_deadline);

DROP TRIGGER IF EXISTS trigger_mail_activity_write_date ON mail_activity;
CREATE TRIGGER trigger_mail_activity_write_date
    BEFORE UPDATE ON mail_activity
    FOR EACH ROW
    EXECUTE FUNCTION update_write_date_column();

-- The reference's default activity types, one row per mail module xmlid. The
-- insert is guarded on the xmlid so re-running the migration is a no-op.
INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'Email', 'fa-envelope', NULL, 3, 'default', 0, 'days', 'previous_activity', false, true
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_email');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_email', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'Email'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'Call', 'fa-phone', NULL, 6, 'phonecall', 2, 'days', 'previous_activity', false, true
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_call');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_call', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'Call'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'Meeting', 'fa-users', NULL, 9, 'meeting', 0, 'days', 'previous_activity', false, true
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_meeting');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_meeting', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'Meeting'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'To-Do', 'fa-check', NULL, 12, 'default', 5, 'days', 'previous_activity', false, true
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_todo');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_todo', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'To-Do'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'Upload Document', 'fa-upload', NULL, 25, 'upload_file', 5, 'days', 'previous_activity', false, true
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_upload_document');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_upload_document', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'Upload Document'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

INSERT INTO mail_activity_type (name, icon, decoration_type, sequence, category, delay_count, delay_unit, delay_from, keep_done, active)
SELECT 'Exception', 'fa-warning', 'warning', 99, 'default', 0, 'days', 'previous_activity', false, false
WHERE NOT EXISTS (SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mail_activity_data_warning');
INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'mail', 'mail_activity_data_warning', 'mail.activity.type', id FROM mail_activity_type WHERE name = 'Exception'
ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id;

-- base.group_user access to the new models, mirroring the reference: an internal
-- user reads activity types and has full rights on activities (an activity is
-- created/completed by the user it is assigned to).
INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'mail.activity.type.user', m.id, g.id, true, false, false, false, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.activity.type' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.activity.type.user');

INSERT INTO ir_model_access (
    name, model_id, group_id,
    perm_read, perm_write, perm_create, perm_unlink,
    active, create_date, write_date
)
SELECT 'mail.activity.user', m.id, g.id, true, true, true, true, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.activity' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.activity.user');
