-- ir_sequence_date_range: per-date-range counters for sequences whose
-- use_date_range flag is set. Mirrors Odoo 18's ir_sequence_date_range model
-- (base/models/ir_sequence.py), which next_by_code/next_by_id select by
-- date_from <= date <= date_to and advance instead of the parent sequence row.
CREATE TABLE IF NOT EXISTS ir_sequence_date_range (
    id SERIAL PRIMARY KEY,
    sequence_id INTEGER NOT NULL REFERENCES ir_sequence(id) ON DELETE CASCADE,
    date_from DATE NOT NULL,
    date_to DATE NOT NULL,
    number_next INTEGER NOT NULL DEFAULT 1,
    create_date TIMESTAMP WITHOUT TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP WITHOUT TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS ir_sequence_date_range_uniq
    ON ir_sequence_date_range (sequence_id, date_from, date_to);
CREATE INDEX IF NOT EXISTS ir_sequence_date_range_sequence_id_idx
    ON ir_sequence_date_range (sequence_id);
