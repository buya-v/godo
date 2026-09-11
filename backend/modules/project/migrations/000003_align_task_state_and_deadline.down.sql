ALTER TABLE project_task ALTER COLUMN state SET DEFAULT 'normal';

ALTER TABLE project_task
    ALTER COLUMN date_deadline TYPE DATE
    USING date_deadline::date;
