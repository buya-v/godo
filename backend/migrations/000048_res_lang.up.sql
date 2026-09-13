-- res.lang: godo had no language model or table at all, so there was no
-- language table to hold the active-language row or the formatting defaults the
-- i18n layer formats dates and numbers with. Capability I18N-001 is recorded as
-- not comparable for that reason: the language subtest in
-- internal/compatdiff/context_differential_test.go could not look the active
-- language up on godo.
--
-- Fields follow the reference's stored set for res.lang: name, code, iso_code,
-- url_code, direction, date_format, time_format, week_start, grouping,
-- decimal_point, thousands_sep and active, plus the standard audit columns.
-- display_name, short_time_format and the flag_image fields are computed by the
-- reference and are not stored, so they are not modelled here.
--
-- Seed data is taken from the pinned Odoo 18 reference itself rather than typed
-- by hand, so the reference codes match exactly. en_US is the one active row,
-- exactly as the reference has it; the other ten locales godo's own i18n layer
-- supports (backend/internal/i18n/locale.go and frontend/src/i18n/locale.ts)
-- are seeded inactive with the reference's values for the same codes. This is a
-- working subset, not the reference's full 92 languages.
CREATE TABLE IF NOT EXISTS res_lang (
    id SERIAL PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    code VARCHAR(16) NOT NULL,
    iso_code VARCHAR(16),
    url_code VARCHAR(16),
    direction VARCHAR(8),
    date_format VARCHAR(64),
    time_format VARCHAR(64),
    week_start VARCHAR(8),
    -- GROUPING is a reserved word, so the column is quoted everywhere it is
    -- named. Resolving it with the rest of the selection happens in the ORM.
    "grouping" VARCHAR(16),
    decimal_point VARCHAR(8),
    thousands_sep VARCHAR(8),
    active BOOLEAN DEFAULT TRUE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

-- The language code identifies the row, so a duplicate is a data error.
CREATE UNIQUE INDEX IF NOT EXISTS idx_res_lang_code ON res_lang(code);

INSERT INTO res_lang (
    name, code, iso_code, url_code, direction, date_format, time_format,
    week_start, "grouping", decimal_point, thousands_sep, active
) VALUES
    ('English (US)', 'en_US', 'en', 'en', 'ltr', '%m/%d/%Y', '%H:%M:%S', '7', '[3,0]', '.', ',', TRUE),
    ('English (UK)', 'en_GB', 'en_GB', 'en_GB', 'ltr', '%d/%m/%Y', '%H:%M:%S', '1', '[3,0]', '.', ',', FALSE),
    ('French / Français', 'fr_FR', 'fr', 'fr', 'ltr', '%d/%m/%Y', '%H:%M:%S', '1', '[3,0]', ',', chr(160), FALSE),
    ('German / Deutsch', 'de_DE', 'de', 'de', 'ltr', '%d.%m.%Y', '%H:%M:%S', '1', '[3,0]', ',', '.', FALSE),
    ('Spanish / Español', 'es_ES', 'es', 'es_ES', 'ltr', '%d/%m/%Y', '%H:%M:%S', '1', '[3,0]', ',', '.', FALSE),
    ('Italian / Italiano', 'it_IT', 'it', 'it', 'ltr', '%d/%m/%Y', '%H:%M:%S', '1', '[3,0]', ',', '.', FALSE),
    ('Portuguese (BR) / Português (BR)', 'pt_BR', 'pt_BR', 'pt_BR', 'ltr', '%d/%m/%Y', '%H:%M:%S', '7', '[3,0]', ',', '.', FALSE),
    ('Japanese / 日本語', 'ja_JP', 'ja', 'ja', 'ltr', '%Y年%m月%d日', '%H時%M分%S秒', '7', '[3,0]', '.', ',', FALSE),
    ('Chinese (Simplified) / 简体中文', 'zh_CN', 'zh_CN', 'zh_CN', 'ltr', '%Y年%m月%d日', '%H时%M分%S秒', '7', '[3,0]', '.', ',', FALSE),
    ('Dutch / Nederlands', 'nl_NL', 'nl', 'nl', 'ltr', '%d-%m-%Y', '%H:%M:%S', '1', '[3,0]', ',', '.', FALSE),
    ('Russian / русский язык', 'ru_RU', 'ru', 'ru', 'ltr', '%d.%m.%Y', '%H:%M:%S', '1', '[3,0]', ',', chr(160), FALSE)
ON CONFLICT (code) DO NOTHING;
