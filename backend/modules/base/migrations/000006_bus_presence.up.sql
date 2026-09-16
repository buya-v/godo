-- BUS-001f: bus.presence, the presence table the reference's
-- bus.presence.update_presence writes and reads.
--
-- The pinned reference's bus_presence table (measured read-only with \d on
-- godo_ref_apps) has id, user_id, status, last_poll, last_presence, guest_id,
-- a partial unique index on user_id, a partial unique index on guest_id and a
-- CHECK that exactly one of user_id/guest_id is set. guest_id belongs to
-- mail.guest, which godo does not model, so it is excluded and user_id is
-- required instead of the two-column check. status is a varchar (the model
-- declares a selection) and last_poll/last_presence are timestamps without
-- time zone, like the reference's columns.
CREATE TABLE IF NOT EXISTS bus_presence (
	id SERIAL PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES res_users(id) ON DELETE CASCADE,
	status VARCHAR,
	last_poll TIMESTAMP WITHOUT TIME ZONE,
	last_presence TIMESTAMP WITHOUT TIME ZONE
);

-- The reference creates this index in bus.presence.init(): one presence row per
-- user. It is what makes the update an upsert rather than a duplicate insert.
CREATE UNIQUE INDEX IF NOT EXISTS bus_presence_user_unique
	ON bus_presence (user_id) WHERE user_id IS NOT NULL;

INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'bus.presence', 'User Presence', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'bus.presence');

-- The reference grants every internal user full rights on bus.presence
-- (ir_model_access 'bus.presence' for Internal User). The reference also grants
-- them to Portal; godo has no Portal group, so only the Internal User row is
-- reproduced.
INSERT INTO ir_model_access (
	name, model_id, group_id,
	perm_read, perm_write, perm_create, perm_unlink,
	active, create_date, write_date
)
SELECT 'bus.presence', m.id, g.id, true, true, true, true, true, NOW(), NOW()
FROM ir_model m, res_groups g
WHERE m.model = 'bus.presence' AND g.name = 'Internal User'
  AND NOT EXISTS (SELECT 1 FROM ir_model_access a WHERE a.name = 'bus.presence');
