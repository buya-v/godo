-- Reverses 000008: remove project.project.privacy_visibility.
ALTER TABLE project_project
    DROP COLUMN IF EXISTS privacy_visibility;
