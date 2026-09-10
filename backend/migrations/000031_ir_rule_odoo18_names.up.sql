-- Align ir.rule with the pinned Odoo 18 reference.
--
--   domain      -> domain_force   (the reference's name for the rule expression)
--   groups_ids  -> groups         (the reference's name for the group relation)
--
-- `global` already matches the reference and is left alone.
--
-- ir_rule additionally carries two vestigial columns -- domain_force and
-- global_rule -- created only by the test schema in internal/testutil and never
-- read by the model, which registered domain/groups_ids/global. The empty
-- domain_force is dropped first so the real column can take its name.
--
-- Column-existence guards are NESTED rather than ANDed with a data check.
-- PL/pgSQL plans an IF expression as a single query, so
-- `IF EXISTS (...column...) AND NOT EXISTS (SELECT ... WHERE that_column ...)`
-- still parses the column reference after the column is gone and fails with
-- 42703 on a second run. Nesting keeps the data check unplanned unless the
-- column is actually present, which makes this migration idempotent.

DO $$
BEGIN
    -- Drop the unused placeholder so `domain` can take the name.
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'domain_force')
       AND EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'domain') THEN
        IF NOT EXISTS (SELECT 1 FROM ir_rule WHERE domain_force IS NOT NULL) THEN
            ALTER TABLE ir_rule DROP COLUMN domain_force;
        END IF;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'domain')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'domain_force') THEN
        ALTER TABLE ir_rule RENAME COLUMN domain TO domain_force;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'groups_ids')
       AND NOT EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'groups') THEN
        ALTER TABLE ir_rule RENAME COLUMN groups_ids TO groups;
    END IF;

    -- global_rule is the other vestigial column; the model uses `global`.
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'global_rule') THEN
        IF NOT EXISTS (SELECT 1 FROM ir_rule WHERE global_rule IS TRUE) THEN
            ALTER TABLE ir_rule DROP COLUMN global_rule;
        END IF;
    END IF;
END $$;
