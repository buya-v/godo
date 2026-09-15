-- APP-PROJ-001b: restore the state before 000009 -- remove the four project
-- record rules this migration added and put back the single inert rule (and its
-- ir_model_data xmlid) that the module data used to declare.

DELETE FROM rule_group_rel
WHERE rule_id IN (
    SELECT r.id
    FROM ir_rule r
    JOIN ir_model m ON m.id = r.model_id
    WHERE (m.model = 'project.project'
           AND r.name IN ('Project: employees: following required for follower-only projects',
                          'Project: project manager: see all'))
       OR (m.model = 'project.task'
           AND r.name IN ('Project/Task: employees: follow required for follower-only projects',
                          'Project/Task: project manager: see all tasks linked to a project or its own tasks'))
);

DELETE FROM ir_rule
WHERE (name IN ('Project: employees: following required for follower-only projects',
                'Project: project manager: see all')
       AND model_id IN (SELECT id FROM ir_model WHERE model = 'project.project'))
   OR (name IN ('Project/Task: employees: follow required for follower-only projects',
                'Project/Task: project manager: see all tasks linked to a project or its own tasks')
       AND model_id IN (SELECT id FROM ir_model WHERE model = 'project.task'));

INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
SELECT 'Task: User sees own tasks', m.id,
       '["|", ["user_id", "=", false], ["user_id", "=", "user.id"]]',
       NULL, true, false
FROM ir_model m
WHERE m.model = 'project.task'
  AND NOT EXISTS (
      SELECT 1 FROM ir_rule r
      WHERE r.name = 'Task: User sees own tasks' AND r.model_id = m.id
  );

INSERT INTO ir_model_data (module, name, model, res_id)
SELECT 'project', 'rule_project_task_user', 'ir.rule', r.id
FROM ir_rule r
JOIN ir_model m ON m.id = r.model_id
WHERE m.model = 'project.task'
  AND r.name = 'Task: User sees own tasks'
  AND NOT EXISTS (
      SELECT 1 FROM ir_model_data d
      WHERE d.module = 'project' AND d.name = 'rule_project_task_user'
  );
