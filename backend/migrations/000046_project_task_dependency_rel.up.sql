-- Recreate the project task dependency junction that migration 000023 failed to
-- create on databases which had already run it.
--
-- 000023 guards on to_regclass('project_task'), but core migrations run before
-- the optional project module installs, so on a database that already recorded
-- 000023 the guard returned early and the migration was still marked applied.
-- The junction was therefore never created, even though project_task existed
-- afterwards. registry project.task.depend_on_ids declares
-- project_task_dependency_rel(task_id, depend_on_id); without the table every
-- many2many command against that field failed.
--
-- This migration runs at server start on an existing database, where
-- project_task is present, and is skipped harmlessly on a fresh database (the
-- project module migration 000004 owns the table there).
DO $$
BEGIN
    IF to_regclass('public.project_task') IS NULL THEN
        RETURN;
    END IF;

    CREATE TABLE IF NOT EXISTS project_task_dependency_rel (
        task_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
        depend_on_id INTEGER NOT NULL REFERENCES project_task(id) ON DELETE CASCADE,
        PRIMARY KEY (task_id, depend_on_id),
        CHECK (task_id != depend_on_id)
    );

    CREATE INDEX IF NOT EXISTS idx_project_task_dependency_task ON project_task_dependency_rel(task_id);
    CREATE INDEX IF NOT EXISTS idx_project_task_dependency_depend ON project_task_dependency_rel(depend_on_id);

    COMMENT ON TABLE project_task_dependency_rel IS 'Many-to-many relationship for task dependencies. task_id depends on depend_on_id (depend_on_id must complete before task_id can start)';
END $$;
