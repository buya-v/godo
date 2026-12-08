-- ir_sequence.prefix and suffix were VARCHAR(50). Odoo stores them as
-- unbounded char fields, and an interpolated prefix such as
-- "ZQ7/%(year)s%(month)s/%(range_year)s-%(range_month)s-" is already 51
-- characters. Widen both to match the rest of the schema.
ALTER TABLE ir_sequence ALTER COLUMN prefix TYPE VARCHAR(255);
ALTER TABLE ir_sequence ALTER COLUMN suffix TYPE VARCHAR(255);
