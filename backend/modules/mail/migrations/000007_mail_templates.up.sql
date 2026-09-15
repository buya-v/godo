-- MAIL-002d: mail.template and the mail.message.subject column the reference
-- stores when a rendered template is posted.
--
-- The reference renders mail.template.subject with the inline-template engine
-- ({{ object.field }} placeholders) and body_html with QWeb by default; QWeb
-- rendering is an accepted exclusion (user decision 2026-09-14, TECH-004), so
-- godo stores a render_engine selection and refuses qweb/qweb_view templates
-- in message_post_with_source. Only the fields godo can store and render are
-- created.
--
-- The ir_model row is inserted idempotently, exactly as BootstrapModuleModels
-- would, so the access rows below match even on a database where the model was
-- not bootstrapped yet (the same trap 000006 fixed for mail.activity). The
-- reference's ir_model name for mail.template is 'Email Templates', which is
-- also the registry description, so the bootstrap upsert by model agrees.

CREATE TABLE IF NOT EXISTS mail_template (
	id SERIAL PRIMARY KEY,
	name VARCHAR(255) NOT NULL,
	model_id INTEGER REFERENCES ir_model(id) ON DELETE SET NULL,
	model VARCHAR(255),
	subject VARCHAR(255),
	body_html TEXT,
	render_engine VARCHAR(50) NOT NULL DEFAULT 'inline_template',
	email_from VARCHAR(255),
	user_id INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	description TEXT,
	active BOOLEAN DEFAULT true,
	create_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	write_date TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
	create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
	write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

ALTER TABLE mail_message ADD COLUMN IF NOT EXISTS subject VARCHAR(255);

INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'mail.template', 'Email Templates', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'mail.template');

-- The reference grants base.group_user full rights on mail.template
-- (ir_model_access 'mail.template' for Internal User).
INSERT INTO ir_model_access (
	name, model_id, group_id,
	perm_read, perm_write, perm_create, perm_unlink,
	active, create_date, write_date
)
SELECT 'mail.template.user', m.id, g.id, true, true, true, true, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'mail.template' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'mail.template.user');
