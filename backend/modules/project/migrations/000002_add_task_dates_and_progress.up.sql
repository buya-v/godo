-- Backfill project.task columns that the model declares but which were not
-- created by the original project_task table definition. This migration repairs
-- installs that predate the columns being added to 000001_create_project_tables.
ALTER TABLE project_task
    ADD COLUMN IF NOT EXISTS date_start DATE,
    ADD COLUMN IF NOT EXISTS date_end DATE,
    ADD COLUMN IF NOT EXISTS progress INTEGER DEFAULT 0;
