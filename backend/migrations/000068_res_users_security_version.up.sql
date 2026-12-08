-- Revocation counter for a user's rights and sessions (security-and-base G2).
-- Every token carries the value it was issued at (JWT claim "sv"); the request
-- middleware reads the current value by primary key and rejects a token whose
-- value is lower. Changing a user's groups, active flag, superuser flag,
-- password or companies, and logging out, increment it. The in-memory group and
-- user-info caches are keyed by (user, security_version), so an increment made
-- by any process invalidates every process's cache on its next request.
ALTER TABLE res_users ADD COLUMN IF NOT EXISTS security_version BIGINT NOT NULL DEFAULT 1;
