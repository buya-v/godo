-- MAIL-001l: drop the godo-only audit columns from mail.followers.
--
-- mail.followers is a join-like model. The pinned Odoo 18 reference
-- (godo_ref_apps) declares exactly display_name, email, id, is_active, name,
-- partner_id, res_id, res_model and subtype_ids on it -- no create_date,
-- create_uid, write_date or write_uid. Odoo omits the audit columns on this
-- model; godo declared all four in the registry (models/mail_models.go) and
-- carried them in mail_followers.
--
-- MAIL-001k refused this drop because the create path stamped create_date /
-- write_date unconditionally. That blocker is fixed (b875678): the create path
-- now gates on auditTimestampColumns(reg, model), which stamps a timestamp
-- column only when the registry declares it, and the authorship columns are
-- gated the same way. The write path was already gated by
-- modelNeedsWriteDate, which returns true as soon as the registry declares
-- write_date -- so its information_schema fallback never runs for this model.
-- The registry declaration and the column drop must move together: with the
-- fields removed from the registry neither path stamps them, and with the
-- columns dropped nothing can read or write them.
--
-- mail_followers carries a BEFORE UPDATE trigger
-- (trigger_mail_followers_write_date, created by 000001) that assigns
-- NEW.write_date. It must be dropped with the column or every later UPDATE on
-- the table fails; the down migration restores both.
--
-- Measured before the drop on godo_oh: 80 mail_followers rows and no follower
-- query in the backend selects or orders by the four columns.

DROP TRIGGER IF EXISTS trigger_mail_followers_write_date ON mail_followers;

ALTER TABLE mail_followers DROP COLUMN IF EXISTS create_date;
ALTER TABLE mail_followers DROP COLUMN IF EXISTS write_date;
ALTER TABLE mail_followers DROP COLUMN IF EXISTS create_uid;
ALTER TABLE mail_followers DROP COLUMN IF EXISTS write_uid;
