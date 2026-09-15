-- MAIL-002b: register mail.activity.type / mail.activity in ir_model and grant
-- base.group_user the same access the reference does.
--
-- 000004_mail_activities.up.sql inserts the access rows by joining ir_model,
-- but module migrations run before the installer bootstraps the module's models
-- into ir_model (installModule: createSchema, then BootstrapModuleModels), and
-- an upgrade of an already-installed module never bootstraps the models it
-- gained. The join therefore matched no rows on a fresh install and no rows on
-- an upgraded one, so 'mail.activity.user' was never created: every non-
-- superuser method call on mail.activity was refused with AccessError, while
-- the reference grants base.group_user full rights on the model. The tables and
-- the reference's default activity types are still created by 000004.
--
-- This migration runs after 000004 and creates the ir_model rows itself
-- (idempotently, exactly as BootstrapModuleModels would) before re-asserting
-- the access rows 000004 intended. On a database where the models were already
-- bootstrapped it is a no-op beyond re-asserting the same rows.

-- The names are the reference's own (mail.activity -> "Activity",
-- mail.activity.type -> "Activity Type", read from godo_ref_apps ir_model).
-- godo's registry describes them as "Activities"/"Activity Types", which
-- collide with godo's crm.activity/crm.activity.type rows on ir_model's unique
-- name index; using the reference names here lets BootstrapModuleModels upsert
-- by model later without tripping that index.
INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'mail.activity.type', 'Activity Type', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'mail.activity.type');

INSERT INTO ir_model (model, name, state, create_date, write_date)
SELECT 'mail.activity', 'Activity', 'manual', NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM ir_model WHERE model = 'mail.activity');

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
