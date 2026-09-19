-- MAIL-002l: mail.activity.res_name, the reference's stored computed field.
--
-- Measured on the pinned Odoo 18 reference (godo_ref_apps) with fields_get and
-- ZQ7 probes: mail.activity.res_name is char "Document Name", readonly true,
-- store true, required false, compute _compute_res_name, depends on
-- res_model/res_id (mail_activity.py:68,144). Its Postgres column is
-- character varying, like res_model.
--
--   @api.depends('res_model', 'res_id')
--   def _compute_res_name(self):
--       for activity in self:
--           activity.res_name = activity.res_model and \
--               self.env[activity.res_model].browse(activity.res_id).display_name
--
-- The value is the related record's display_name. Measured: creating an
-- activity on a ZQ7 partner stores the partner's display_name; renaming that
-- partner afterwards leaves res_name stale (only res_model/res_id writes
-- recompute it); an activity on a ZQ7 crm.lead stores the lead's
-- display_name, so the compute follows res_model generically.
--
-- The declaration and the compute live in
-- modules/mail/models/mail_models.go and internal/models/mail_methods.go.
-- godo stored res_model/res_id but had no res_name column, so this migration
-- adds it and fails loudly if the shape drifts from the reference's.

ALTER TABLE mail_activity ADD COLUMN IF NOT EXISTS res_name VARCHAR(255);

COMMENT ON COLUMN mail_activity.res_name IS
    'MAIL-002l: stored computed display_name of the record res_model/res_id points at; char, readonly, store true, as the reference declares it.';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'mail_activity' AND column_name = 'res_name'
          AND data_type = 'character varying'
    ) THEN
        RAISE EXCEPTION 'MAIL-002l: mail_activity.res_name must be a varchar column like the reference';
    END IF;
END $$;
