-- Reverses 000017: res.company no longer classifies its organisation type.
ALTER TABLE res_company DROP COLUMN IF EXISTS organisation_type;
