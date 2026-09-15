-- Reverting MAIL-001d drops only the foreign key 000060 added. The partner_id
-- column and the partners the up migration created for existing users are left
-- in place: they are the users' partners now, other code reads the column, and
-- re-running the up migration must not create a second partner per user.
ALTER TABLE res_users DROP CONSTRAINT IF EXISTS res_users_partner_id_fkey;
