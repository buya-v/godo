-- Align two same-named project.task fields with the pinned Odoo 18 reference.
--
--  * state defaulted to 'normal' (a godo-only word). Odoo 18's project.task
--    defaults state to '01_in_progress' when a task is created without one.
--  * date_deadline was DATE. Odoo 18 declares it a datetime, so a date-only
--    value round-trips with a different wire form. Both fields carry the same
--    name in both systems, so the shape mismatch is visible through the API.
ALTER TABLE project_task ALTER COLUMN state SET DEFAULT '01_in_progress';

ALTER TABLE project_task
    ALTER COLUMN date_deadline TYPE TIMESTAMP
    USING date_deadline::timestamp;
