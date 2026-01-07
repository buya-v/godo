-- Remove saved filters model and table

-- Remove model fields
DELETE FROM ir_model_fields WHERE model_id = (SELECT id FROM ir_model WHERE model = 'ir.filters');

-- Remove model
DELETE FROM ir_model WHERE model = 'ir.filters';

-- Drop table
DROP TABLE IF EXISTS ir_filters;
