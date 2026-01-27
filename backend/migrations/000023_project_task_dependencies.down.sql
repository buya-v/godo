-- Drop dependency relationship table
DROP TABLE IF EXISTS project_task_dependency_rel;

-- Remove added columns from project_task
ALTER TABLE project_task
DROP COLUMN IF EXISTS date_start,
DROP COLUMN IF EXISTS date_end,
DROP COLUMN IF EXISTS progress;
