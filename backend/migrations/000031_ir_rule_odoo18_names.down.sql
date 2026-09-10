DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'domain_force') THEN
        ALTER TABLE ir_rule RENAME COLUMN domain_force TO domain;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'ir_rule' AND column_name = 'groups') THEN
        ALTER TABLE ir_rule RENAME COLUMN groups TO groups_ids;
    END IF;
END $$;
