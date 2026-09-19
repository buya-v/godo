-- Reverse APP-PROJ-001e. Restores the godo-only columns and the godo types.
-- The up migration drops no non-default data (every project_task.progress value
-- was 0), so progress restarts at its default and date_start at NULL; a
-- project_project.date value is truncated to a day when it moves back to the
-- legacy date_end DATE.

DO $$
BEGIN
    -- project.task.date_end TIMESTAMP -> DATE.
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_task' AND column_name = 'date_end'
    ) THEN
        ALTER TABLE project_task ALTER COLUMN date_end TYPE DATE USING date_end::date;
    END IF;

    -- project.project: the reference's `date` moves back to the legacy date_end.
    -- If date_end already exists, preserve `date` where date_end is null.
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date'
    ) AND NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date_end'
    ) THEN
        ALTER TABLE project_project RENAME COLUMN date TO date_end;
    ELSIF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date'
    ) AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date_end'
    ) THEN
        UPDATE project_project SET date_end = date WHERE date_end IS NULL AND date IS NOT NULL;
    END IF;
END $$;

ALTER TABLE project_task ADD COLUMN IF NOT EXISTS date_start DATE;
ALTER TABLE project_task ADD COLUMN IF NOT EXISTS progress INTEGER DEFAULT 0;

-- Restore the project.project arches to name date_end.
UPDATE ir_ui_view
SET arch = replace(arch, 'name="date"', 'name="date_end"'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.project' AND arch LIKE '%name="date"%';

-- Restore the pre-user_ids project.task search arch (migration 000010's down
-- performs the same rewrite; keeping it here makes 000011 reversible alone).
UPDATE ir_ui_view
SET arch = '<search string="Tasks">
    <field name="name"/>
    <field name="stage_id"/>
    <field name="project_id"/>
    <field name="partner_id"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search';
