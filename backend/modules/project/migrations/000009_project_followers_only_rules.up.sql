-- APP-PROJ-001b: the followers-only project.project/project.task record rules
-- the pinned Odoo 18 reference defines in project.
--
-- Before this migration godo shipped a single project.task rule, 'Task: User
-- sees own tasks' (xmlid project.rule_project_task_user), with no groups and
-- global=false. godo's rule checker applies a non-global rule only to users in
-- one of its groups, so that rule restricted nobody -- a project user saw every
-- task. It is deleted here (its rule_group_rel rows, its ir_rule row and its
-- ir_model_data xmlid), and the module data no longer declares it.
--
-- The reference declares these project rules; four are reproduced here, bound
-- to the groups godo keeps in base/project in place of the reference's implied
-- chain (godo has no implied-groups relation, so each group carries the
-- effective set of the reference's implied chain).
--
--   project.project 'Project: employees: following required for follower-only
--   projects' -> base.group_user
--       ["|", ["privacy_visibility", "!=", "followers"],
--             ["message_partner_ids", "in", ["user.partner_id"]]]
--       The reference writes ('message_partner_ids', 'in',
--       [user.partner_id.id]); godo's domain_force is JSON, so the acting
--       user's partner is the string "user.partner_id", which the
--       message_partner_ids function-search registration (mail_methods.go)
--       resolves from the database.
--
--   project.project 'Project: project manager: see all' ->
--   project.group_project_manager
--       [["id", ">", 0]]  (always true; the reference writes [(1, '=', 1)])
--
--   project.task 'Project/Task: employees: follow required for follower-only
--   projects' -> base.group_user (read only in the reference)
--       ["|", "&", ["project_id", "!=", false],
--             "|", ["project_id.privacy_visibility", "!=", "followers"],
--                  ["project_id.message_partner_ids", "in", ["user.partner_id"]],
--             "|", ["message_partner_ids", "in", ["user.partner_id"]],
--                  ["user_id", "=", "user.id"]]
--       The reference's last leaf is ('user_ids', 'in', user.id); godo's
--       project.task has user_id, not user_ids, so it is written as
--       ("user_id", "=", "user.id"). Both dotted paths are resolved by
--       resolveRuleDomainFields before the parser compiles the WHERE clause.
--
--   project.task 'Project/Task: project manager: see all tasks linked to a
--   project or its own tasks' -> project.group_project_manager
--       ["|", ["project_id", "!=", false], ["user_id", "=", "user.id"]]
--
-- Deliberately not copied and recorded as open work:
--   * the global project.project/project.task multi-company rules belong to
--     SEC-004's multi-company isolation;
--   * the portal rules (base.group_portal, which godo does not model) and the
--     private-task rules.
--
-- The group ids are resolved through ir_model_data and the model through
-- ir_model so the migration works whatever physical ids the rows have. Each
-- insert is skipped when a rule of that name already exists on the model, so
-- the migration is safe to re-run.

-- Remove the inert, group-less rule. Its relation rows go first, then the rule,
-- then the module-data entry that would otherwise point at a missing row.
DELETE FROM rule_group_rel
WHERE rule_id IN (
    SELECT r.id
    FROM ir_rule r
    JOIN ir_model m ON m.id = r.model_id
    WHERE m.model = 'project.task'
      AND r.name = 'Task: User sees own tasks'
);

DELETE FROM ir_rule
WHERE name = 'Task: User sees own tasks'
  AND model_id IN (SELECT id FROM ir_model WHERE model = 'project.task');

DELETE FROM ir_model_data
WHERE module = 'project'
  AND name = 'rule_project_task_user'
  AND model = 'ir.rule';

-- project.project: employees see a project unless it is followers-only and
-- their partner does not follow it.
INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Project: employees: following required for follower-only projects', m.id,
       '["|", ["privacy_visibility", "!=", "followers"], ["message_partner_ids", "in", ["user.partner_id"]]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_user'
 AND d.model = 'res.groups'
WHERE m.model = 'project.project'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Project: employees: following required for follower-only projects'
        AND r.model_id = m.id
  );

-- godo's rule loader reads a rule's groups from ir_rule.groups and from
-- rule_group_rel, so the relation row is written too (Odoo's own layout).
INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'base'
 AND g.name = 'group_user'
 AND g.model = 'res.groups'
WHERE m.model = 'project.project'
  AND r.name = 'Project: employees: following required for follower-only projects'
ON CONFLICT (rule_id, group_id) DO NOTHING;

-- project.project: a project manager sees every project.
INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Project: project manager: see all', m.id,
       '[["id", ">", 0]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'project'
 AND d.name = 'group_project_manager'
 AND d.model = 'res.groups'
WHERE m.model = 'project.project'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Project: project manager: see all' AND r.model_id = m.id
  );

INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'project'
 AND g.name = 'group_project_manager'
 AND g.model = 'res.groups'
WHERE m.model = 'project.project' AND r.name = 'Project: project manager: see all'
ON CONFLICT (rule_id, group_id) DO NOTHING;

-- project.task: employees see a task when its project is not followers-only (or
-- they follow the project), or when they follow or own the task. godo's
-- project.task has user_id, not the reference's user_ids.
INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Project/Task: employees: follow required for follower-only projects', m.id,
       '["|", "&", ["project_id", "!=", false], "|", ["project_id.privacy_visibility", "!=", "followers"], ["project_id.message_partner_ids", "in", ["user.partner_id"]], "|", ["message_partner_ids", "in", ["user.partner_id"]], ["user_id", "=", "user.id"]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'base'
 AND d.name = 'group_user'
 AND d.model = 'res.groups'
WHERE m.model = 'project.task'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Project/Task: employees: follow required for follower-only projects'
        AND r.model_id = m.id
  );

INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'base'
 AND g.name = 'group_user'
 AND g.model = 'res.groups'
WHERE m.model = 'project.task'
  AND r.name = 'Project/Task: employees: follow required for follower-only projects'
ON CONFLICT (rule_id, group_id) DO NOTHING;

-- project.task: a project manager sees every task linked to a project or their
-- own tasks.
INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Project/Task: project manager: see all tasks linked to a project or its own tasks', m.id,
       '["|", ["project_id", "!=", false], ["user_id", "=", "user.id"]]',
       ARRAY[d.res_id], true, false
FROM ir_model m
JOIN ir_model_data d
  ON d.module = 'project'
 AND d.name = 'group_project_manager'
 AND d.model = 'res.groups'
WHERE m.model = 'project.task'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Project/Task: project manager: see all tasks linked to a project or its own tasks'
        AND r.model_id = m.id
  );

INSERT INTO rule_group_rel (rule_id, group_id)
SELECT r.id, g.res_id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
JOIN ir_model_data g
  ON g.module = 'project'
 AND g.name = 'group_project_manager'
 AND g.model = 'res.groups'
WHERE m.model = 'project.task'
  AND r.name = 'Project/Task: project manager: see all tasks linked to a project or its own tasks'
ON CONFLICT (rule_id, group_id) DO NOTHING;
