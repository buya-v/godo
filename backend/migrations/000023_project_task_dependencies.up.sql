-- Project tasks are provided by the optional project module. Defer this
-- migration safely until that module has created project_task.
DO $$
BEGIN
    IF to_regclass('public.project_task') IS NULL THEN
        RETURN;
    END IF;

    ALTER TABLE project_task
        ADD COLUMN IF NOT EXISTS date_start DATE,
        ADD COLUMN IF NOT EXISTS date_end DATE,
        ADD COLUMN IF NOT EXISTS progress INTEGER DEFAULT 0;

-- Create dependency relationship table for project tasks
CREATE TABLE IF NOT EXISTS project_task_dependency_rel (
    task_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
    depend_on_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, depend_on_id),
    CHECK (task_id != depend_on_id)  -- Prevent self-reference
);

-- Index for efficient lookups
CREATE INDEX IF NOT EXISTS idx_project_task_dependency_task ON project_task_dependency_rel(task_id);
CREATE INDEX IF NOT EXISTS idx_project_task_dependency_depend ON project_task_dependency_rel(depend_on_id);

-- Comment for documentation
COMMENT ON TABLE project_task_dependency_rel IS 'Many-to-many relationship for task dependencies. task_id depends on depend_on_id (depend_on_id must complete before task_id can start)';
END $$;
