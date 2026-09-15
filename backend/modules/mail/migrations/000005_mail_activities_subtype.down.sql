-- Reverses 000005: removes the Activities subtype and its xmlid.
DELETE FROM ir_model_data WHERE module = 'mail' AND name = 'mt_activities';
DELETE FROM mail_message_subtype WHERE name = 'Activities'
  AND NOT EXISTS (
    SELECT 1 FROM ir_model_data WHERE module = 'mail' AND name = 'mt_activities'
  );
