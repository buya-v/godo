ALTER TABLE project_task
    DROP COLUMN IF EXISTS date_start,
    DROP COLUMN IF EXISTS date_end,
    DROP COLUMN IF EXISTS progress;
