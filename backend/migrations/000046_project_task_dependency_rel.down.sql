-- See 000023_project_task_dependencies.down.sql: the junction belongs to the
-- optional project module, so dropping it here is best effort.
DROP TABLE IF EXISTS project_task_dependency_rel;
