-- MAIL-002f: the declared-field surface for the two recorded mail.activity
-- divergences. The pinned reference declares mail.activity.res_id as
-- many2one_reference (the field that pairs with res_model to point at any
-- mail.thread record) and mail.activity.type.res_model as a selection over
-- every ir.model whose is_mail_thread flag is set.
--
-- godo's storage already matches the reference's shape -- an integer res_id and
-- a varchar res_model -- so this migration changes no data and no column type.
-- The declaration lives in modules/mail/models/mail_models.go, which
-- fields_get reads. The column comments record the measurement, and the block
-- below fails loudly if a database's storage has drifted from the reference's.

COMMENT ON COLUMN mail_activity.res_id IS
    'MAIL-002f: declared many2one_reference (pairs with res_model); stored as integer, as the reference stores it.';
COMMENT ON COLUMN mail_activity_type.res_model IS
    'MAIL-002f: declared selection over godo''s mail.thread models; stored as varchar, as the reference stores it.';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'mail_activity' AND column_name = 'res_id'
          AND data_type = 'integer'
    ) THEN
        RAISE EXCEPTION 'MAIL-002f: mail_activity.res_id must be an integer column like the reference';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'mail_activity_type' AND column_name = 'res_model'
          AND data_type = 'character varying'
    ) THEN
        RAISE EXCEPTION 'MAIL-002f: mail_activity_type.res_model must be a varchar column like the reference';
    END IF;
END $$;
