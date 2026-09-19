-- APP-PROJ-001e: close the remaining project.task / project.project field
-- divergences against the pinned Odoo 18 reference. Premises read from
-- fields_get on godo_ref_apps before queueing.
--
-- 1. project.project's end field is `date` ('Expiration Date', DATE); the
--    reference has no date_end. Its project.project.date_start ('Start Date',
--    DATE) already matches godo's, so only the end field moves.
-- 2. project.task.date_end is a DATETIME ('Ending Date') on the reference, not
--    the DATE godo declared. The names matched, so the field survey could not
--    see the type divergence; this aligns the type.
-- 3. project.task.date_start DROPPED. The reference's project.task has no
--    date_start; its nearest field, date_assign, is a readonly DATETIME written
--    automatically when a task is created with an assignee (a direct user_ids
--    write on an existing task does not write it), so it does not carry the
--    meaning of godo's user-entered start date. The divergence is recorded in
--    the differential rather than renamed into a name whose meaning differs.
-- 4. project.task.progress DROPPED. The reference has no progress field at all.
--    Before this drop every godo task carried the default 0 (verified on both
--    godo and godo_oh), so no real data is discarded.
--
-- Stored arches: the project list/form views name date_end, which no longer
-- exists. This migration rewrites them to the reference's field name, and
-- repairs the project.task search arch to name user_ids. The latter is the
-- stored-arch half of APP-PROJ-001d: migration 000010 rewrote it when it ran,
-- but the copy applied to some databases predated the user_ids block, so the
-- search view still names the dropped project_task.user_id column. Rewriting it
-- here keeps an existing database from serving an arch that points at a column
-- the registry no longer defines; the module XML covers fresh installs.

-- project.project: rename the godo-only date_end to the reference's `date`.
-- If a partially provisioned database already has both columns, keep `date`
-- (the reference name), backfill it from date_end where it is null so no value
-- is lost, then drop the leftover.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date_end'
    ) AND NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date'
    ) THEN
        ALTER TABLE project_project RENAME COLUMN date_end TO date;
    ELSIF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date_end'
    ) AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date'
    ) THEN
        UPDATE project_project SET date = date_end WHERE date IS NULL AND date_end IS NOT NULL;
        ALTER TABLE project_project DROP COLUMN date_end;
    END IF;

    -- The reference's project.project.date is a DATE.
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_project' AND column_name = 'date'
    ) THEN
        ALTER TABLE project_project ALTER COLUMN date TYPE DATE USING date::date;
    END IF;
END $$;

-- project.task.date_end DATE -> TIMESTAMP to match the reference's DATETIME.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'project_task' AND column_name = 'date_end'
    ) THEN
        ALTER TABLE project_task ALTER COLUMN date_end TYPE TIMESTAMP USING date_end::timestamp;
    END IF;
END $$;

ALTER TABLE project_task DROP COLUMN IF EXISTS date_start;
ALTER TABLE project_task DROP COLUMN IF EXISTS progress;

-- Stored arches used by existing databases (the module XML covers fresh
-- installs). Scoped to the project.project model so the calendar attribute
-- date_start="..." on project.task is untouched.
UPDATE ir_ui_view
SET arch = replace(arch, 'name="date_end"', 'name="date"'),
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.project' AND arch LIKE '%name="date_end"%';

UPDATE ir_ui_view
SET arch = '<search string="Tasks">
    <field name="name"/>
    <field name="stage_id"/>
    <field name="project_id"/>
    <field name="partner_id"/>
    <field name="user_ids"/>
</search>',
    write_date = CURRENT_TIMESTAMP
WHERE model = 'project.task' AND type = 'search' AND name = 'project.task.search';
