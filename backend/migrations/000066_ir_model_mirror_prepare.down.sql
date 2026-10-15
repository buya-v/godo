-- Reverses 000066_ir_model_mirror_prepare: puts back the 'manual' state and
-- the godo-only UNIQUE (name) constraint.
--
-- On a database whose ir_model was written only by code and seeds -- which is
-- every database the up migration documents -- this is an exact inverse. Before
-- the up migration the only 'base' row was 'ir.filters', inserted with
-- state='base' by 000014_add_saved_filters.up.sql:31. Every other row came from
-- one of the nine remaining non-test writers enumerated in the up migration,
-- and the eight of those that write state at all hard-code 'manual' (the
-- ninth, 000016, UPDATEs name only and so never created a row's state). That
-- uniformity is precisely what this restore depends on. So 'manual' everywhere
-- except 'ir.filters' restores the pre-000066 values exactly and leaves
-- 000014's own invariant intact. (A dev database may additionally hold test
-- residue whose state was already 'base' -- e.g. 'test.fk.model' in the local
-- dev DB. That is leftover test data, not a schema fact, and is not encoded
-- here: it comes back as 'manual'.)
UPDATE ir_model
   SET state = 'manual'
 WHERE model <> 'ir.filters'
   AND state IS DISTINCT FROM 'manual';

-- Re-adding UNIQUE (name) CAN FAIL, and that failure is correct -- do not
-- "fix" it with a dedup, a rename or a partial index. Between the up migration
-- and this rollback, the upsert in T2 may legitimately have written two models
-- the same label, exactly as the pinned reference does in four places. If so
-- this statement raises SQLSTATE 23505 (unique_violation).
--
-- Exact behaviour chosen on that failure: none. The whole down migration is
-- rolled back. `godo migrate down` runs the file in one transaction with a
-- deferred rollback (backend/cmd/godo/migrate.go:164-195), so a 23505 here
-- aborts the UPDATE above as well: state stays 'base', the constraint stays
-- absent, and the database is left exactly as the up migration left it -- no
-- half-rolled-back state. The operator sees the violating labels in the error
-- and must decide what to do about the colliding models; silently discarding
-- one of them is not this migration's call to make. (Note that `migrate down`
-- does not delete the schema_migrations row either way; that is pre-existing
-- behaviour for every down migration in this tree, not specific to 000066.)
ALTER TABLE ir_model ADD CONSTRAINT ir_model_name_key UNIQUE (name);
