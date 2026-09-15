-- MAIL-001d: in the reference res.users _inherits res.partner, so partner_id
-- is a many2one to res.partner and creating a user without one creates the
-- partner. godo never registered the field nor backfilled the column, so
-- res_users.partner_id was NULL for almost every user; message_post therefore
-- found no author partner and the creator auto-follow subscribed nobody.
--
-- This adds the column and its foreign key (play-safe: a test database may
-- already carry the column added ad hoc) and then gives every user that has
-- no partner the res.partner the reference would have created for it.

ALTER TABLE res_users
    ADD COLUMN IF NOT EXISTS partner_id INTEGER
        CONSTRAINT res_users_partner_id_fkey REFERENCES res_partner(id) ON DELETE RESTRICT;

-- A partner_id left pointing at a deleted partner (the dev database had one,
-- user 229 from an old test, pointing at partner 1) would make the foreign key
-- fail; clear it so the backfill below gives that user its own partner.
UPDATE res_users u
SET partner_id = NULL
WHERE u.partner_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM res_partner p WHERE p.id = u.partner_id);

-- A database whose column predates this migration (added by a test or a probe)
-- does not gain the foreign key from ADD COLUMN IF NOT EXISTS, so add it
-- explicitly when it is missing.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'res_users_partner_id_fkey'
          AND conrelid = 'res_users'::regclass
    ) THEN
        ALTER TABLE res_users
            ADD CONSTRAINT res_users_partner_id_fkey
            FOREIGN KEY (partner_id) REFERENCES res_partner(id) ON DELETE RESTRICT;
    END IF;
END $$;

-- Give every partnerless user the partner the reference creates on user
-- creation: same name, email and active flag, linked back through partner_id.
DO $$
DECLARE
    rec RECORD;
    new_partner_id INTEGER;
BEGIN
    FOR rec IN
        SELECT id, name, email, active FROM res_users WHERE partner_id IS NULL ORDER BY id
    LOOP
        INSERT INTO res_partner (name, email, active)
        VALUES (rec.name, rec.email, COALESCE(rec.active, true))
        RETURNING id INTO new_partner_id;
        UPDATE res_users SET partner_id = new_partner_id WHERE id = rec.id;
    END LOOP;
END $$;
