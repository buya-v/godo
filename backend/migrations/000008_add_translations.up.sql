-- Translation system for internationalization (i18n)
-- Stores translations for translatable fields

CREATE TABLE IF NOT EXISTS ir_translation (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,           -- Format: "model,field"
    res_id INTEGER,                        -- Resource ID (optional, for field-specific translations)
    lang VARCHAR(10) NOT NULL,            -- Language code (e.g., 'en_US', 'fr_FR')
    value TEXT NOT NULL,                   -- Translated value
    type VARCHAR(50),                      -- Translation type: 'model', 'selection', 'sql_constraint', 'code'
    module VARCHAR(255),                   -- Module name
    state VARCHAR(50) DEFAULT 'translated', -- 'translated', 'to_translate', 'untranslated'
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(name, res_id, lang)
);

-- Indexes for performance
CREATE INDEX idx_ir_translation_name ON ir_translation(name);
CREATE INDEX idx_ir_translation_lang ON ir_translation(lang);
CREATE INDEX idx_ir_translation_name_lang ON ir_translation(name, lang);
CREATE INDEX idx_ir_translation_res_id ON ir_translation(res_id) WHERE res_id IS NOT NULL;

-- Comments for documentation
COMMENT ON TABLE ir_translation IS 'Stores translations for translatable fields and text';
COMMENT ON COLUMN ir_translation.name IS 'Translation key in format "model,field" or "model,field,record_id"';
COMMENT ON COLUMN ir_translation.res_id IS 'Resource ID for record-specific translations (NULL for model-level)';
COMMENT ON COLUMN ir_translation.lang IS 'Language code (ISO 639-1 + ISO 3166-1, e.g., en_US, fr_FR)';
COMMENT ON COLUMN ir_translation.value IS 'Translated text';
COMMENT ON COLUMN ir_translation.type IS 'Translation type: model, selection, sql_constraint, code';
COMMENT ON COLUMN ir_translation.state IS 'Translation state: translated, to_translate, untranslated';

