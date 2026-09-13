-- Many-to-many junction for project.task.depend_on_ids.
--
-- Core migration 000023 tries to create this table but runs before this optional
-- module, so it can never see project_task on a fresh install. The junction
-- therefore belongs to the module that owns project_task.
CREATE TABLE IF NOT EXISTS project_task_dependency_rel (
    task_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
    depend_on_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, depend_on_id),
    CHECK (task_id != depend_on_id)
);

CREATE INDEX IF NOT EXISTS idx_project_task_dependency_task ON project_task_dependency_rel(task_id);
CREATE INDEX IF NOT EXISTS idx_project_task_dependency_depend ON project_task_dependency_rel(depend_on_id);

COMMENT ON TABLE project_task_dependency_rel IS 'Many-to-many relationship for task dependencies. task_id depends on depend_on_id (depend_on_id must complete before task_id can start)';
