-- Five models were registered in the ORM with no table behind them:
-- res.country and res.country.state (modules/base/models/res_country_model.go)
-- and utm.source / utm.medium / utm.campaign (modules/base/models/utm_models.go).
--
-- They were registered on purpose -- crm.lead.source_id, medium_id and
-- campaign_id are many2one fields that need their targets present for relation
-- validation to pass -- but registering a model without creating its table
-- means any read of it fails with "The requested resource type does not exist".
-- It also hid from the field-coverage measurement, which asks fields_get and so
-- saw a full field list and scored these models as fully migrated.
--
-- Columns match what each model actually registers, not the reference's full
-- field set: adding columns no field declares would be inventing surface.

CREATE TABLE IF NOT EXISTS res_country (
    id SERIAL PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    code VARCHAR(8),
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

-- The ISO 3166-1 alpha-2 code identifies a country, so a duplicate is an error.
CREATE UNIQUE INDEX IF NOT EXISTS idx_res_country_code ON res_country(code);

CREATE TABLE IF NOT EXISTS res_country_state (
    id SERIAL PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    code VARCHAR(16),
    country_id INTEGER REFERENCES res_country(id) ON DELETE CASCADE,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_res_country_state_country ON res_country_state(country_id);

CREATE TABLE IF NOT EXISTS utm_source (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS utm_medium (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS utm_campaign (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    create_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL,
    write_uid INTEGER REFERENCES res_users(id) ON DELETE SET NULL
);

-- Countries are read out of the pinned reference rather than typed, so the
-- names and ISO codes match it exactly. The full ISO set is seeded: a partial
-- country list is worse than none, since a partner whose country is missing
-- cannot be represented at all.
INSERT INTO res_country (name, code) VALUES
    ('Andorra', 'AD'),
    ('United Arab Emirates', 'AE'),
    ('Afghanistan', 'AF'),
    ('Antigua and Barbuda', 'AG'),
    ('Anguilla', 'AI'),
    ('Albania', 'AL'),
    ('Armenia', 'AM'),
    ('Angola', 'AO'),
    ('Antarctica', 'AQ'),
    ('Argentina', 'AR'),
    ('American Samoa', 'AS'),
    ('Austria', 'AT'),
    ('Australia', 'AU'),
    ('Aruba', 'AW'),
    ('Åland Islands', 'AX'),
    ('Azerbaijan', 'AZ'),
    ('Bosnia and Herzegovina', 'BA'),
    ('Barbados', 'BB'),
    ('Bangladesh', 'BD'),
    ('Belgium', 'BE'),
    ('Burkina Faso', 'BF'),
    ('Bulgaria', 'BG'),
    ('Bahrain', 'BH'),
    ('Burundi', 'BI'),
    ('Benin', 'BJ'),
    ('Saint Barthélémy', 'BL'),
    ('Bermuda', 'BM'),
    ('Brunei Darussalam', 'BN'),
    ('Bolivia', 'BO'),
    ('Bonaire, Sint Eustatius and Saba', 'BQ'),
    ('Brazil', 'BR'),
    ('Bahamas', 'BS'),
    ('Bhutan', 'BT'),
    ('Bouvet Island', 'BV'),
    ('Botswana', 'BW'),
    ('Belarus', 'BY'),
    ('Belize', 'BZ'),
    ('Canada', 'CA'),
    ('Cocos (Keeling) Islands', 'CC'),
    ('Democratic Republic of the Congo', 'CD'),
    ('Central African Republic', 'CF'),
    ('Congo', 'CG'),
    ('Switzerland', 'CH'),
    ('Côte d''Ivoire', 'CI'),
    ('Cook Islands', 'CK'),
    ('Chile', 'CL'),
    ('Cameroon', 'CM'),
    ('China', 'CN'),
    ('Colombia', 'CO'),
    ('Costa Rica', 'CR'),
    ('Cuba', 'CU'),
    ('Cape Verde', 'CV'),
    ('Curaçao', 'CW'),
    ('Christmas Island', 'CX'),
    ('Cyprus', 'CY'),
    ('Czech Republic', 'CZ'),
    ('Germany', 'DE'),
    ('Djibouti', 'DJ'),
    ('Denmark', 'DK'),
    ('Dominica', 'DM'),
    ('Dominican Republic', 'DO'),
    ('Algeria', 'DZ'),
    ('Ecuador', 'EC'),
    ('Estonia', 'EE'),
    ('Egypt', 'EG'),
    ('Western Sahara', 'EH'),
    ('Eritrea', 'ER'),
    ('Spain', 'ES'),
    ('Ethiopia', 'ET'),
    ('Finland', 'FI'),
    ('Fiji', 'FJ'),
    ('Falkland Islands', 'FK'),
    ('Micronesia', 'FM'),
    ('Faroe Islands', 'FO'),
    ('France', 'FR'),
    ('Gabon', 'GA'),
    ('United Kingdom', 'GB'),
    ('Grenada', 'GD'),
    ('Georgia', 'GE'),
    ('French Guiana', 'GF'),
    ('Guernsey', 'GG'),
    ('Ghana', 'GH'),
    ('Gibraltar', 'GI'),
    ('Greenland', 'GL'),
    ('Gambia', 'GM'),
    ('Guinea', 'GN'),
    ('Guadeloupe', 'GP'),
    ('Equatorial Guinea', 'GQ'),
    ('Greece', 'GR'),
    ('South Georgia and the South Sandwich Islands', 'GS'),
    ('Guatemala', 'GT'),
    ('Guam', 'GU'),
    ('Guinea-Bissau', 'GW'),
    ('Guyana', 'GY'),
    ('Hong Kong', 'HK'),
    ('Heard Island and McDonald Islands', 'HM'),
    ('Honduras', 'HN'),
    ('Croatia', 'HR'),
    ('Haiti', 'HT'),
    ('Hungary', 'HU'),
    ('Indonesia', 'ID'),
    ('Ireland', 'IE'),
    ('Israel', 'IL'),
    ('Isle of Man', 'IM'),
    ('India', 'IN'),
    ('British Indian Ocean Territory', 'IO'),
    ('Iraq', 'IQ'),
    ('Iran', 'IR'),
    ('Iceland', 'IS'),
    ('Italy', 'IT'),
    ('Jersey', 'JE'),
    ('Jamaica', 'JM'),
    ('Jordan', 'JO'),
    ('Japan', 'JP'),
    ('Kenya', 'KE'),
    ('Kyrgyzstan', 'KG'),
    ('Cambodia', 'KH'),
    ('Kiribati', 'KI'),
    ('Comoros', 'KM'),
    ('Saint Kitts and Nevis', 'KN'),
    ('North Korea', 'KP'),
    ('South Korea', 'KR'),
    ('Kuwait', 'KW'),
    ('Cayman Islands', 'KY'),
    ('Kazakhstan', 'KZ'),
    ('Laos', 'LA'),
    ('Lebanon', 'LB'),
    ('Saint Lucia', 'LC'),
    ('Liechtenstein', 'LI'),
    ('Sri Lanka', 'LK'),
    ('Liberia', 'LR'),
    ('Lesotho', 'LS'),
    ('Lithuania', 'LT'),
    ('Luxembourg', 'LU'),
    ('Latvia', 'LV'),
    ('Libya', 'LY'),
    ('Morocco', 'MA'),
    ('Monaco', 'MC'),
    ('Moldova', 'MD'),
    ('Montenegro', 'ME'),
    ('Saint Martin (French part)', 'MF'),
    ('Madagascar', 'MG'),
    ('Marshall Islands', 'MH'),
    ('North Macedonia', 'MK'),
    ('Mali', 'ML'),
    ('Myanmar', 'MM'),
    ('Mongolia', 'MN'),
    ('Macau', 'MO'),
    ('Northern Mariana Islands', 'MP'),
    ('Martinique', 'MQ'),
    ('Mauritania', 'MR'),
    ('Montserrat', 'MS'),
    ('Malta', 'MT'),
    ('Mauritius', 'MU'),
    ('Maldives', 'MV'),
    ('Malawi', 'MW'),
    ('Mexico', 'MX'),
    ('Malaysia', 'MY'),
    ('Mozambique', 'MZ'),
    ('Namibia', 'NA'),
    ('New Caledonia', 'NC'),
    ('Niger', 'NE'),
    ('Norfolk Island', 'NF'),
    ('Nigeria', 'NG'),
    ('Nicaragua', 'NI'),
    ('Netherlands', 'NL'),
    ('Norway', 'NO'),
    ('Nepal', 'NP'),
    ('Nauru', 'NR'),
    ('Niue', 'NU'),
    ('New Zealand', 'NZ'),
    ('Oman', 'OM'),
    ('Panama', 'PA'),
    ('Peru', 'PE'),
    ('French Polynesia', 'PF'),
    ('Papua New Guinea', 'PG'),
    ('Philippines', 'PH'),
    ('Pakistan', 'PK'),
    ('Poland', 'PL'),
    ('Saint Pierre and Miquelon', 'PM'),
    ('Pitcairn Islands', 'PN'),
    ('Puerto Rico', 'PR'),
    ('State of Palestine', 'PS'),
    ('Portugal', 'PT'),
    ('Palau', 'PW'),
    ('Paraguay', 'PY'),
    ('Qatar', 'QA'),
    ('Réunion', 'RE'),
    ('Romania', 'RO'),
    ('Serbia', 'RS'),
    ('Russian Federation', 'RU'),
    ('Rwanda', 'RW'),
    ('Saudi Arabia', 'SA'),
    ('Solomon Islands', 'SB'),
    ('Seychelles', 'SC'),
    ('Sudan', 'SD'),
    ('Sweden', 'SE'),
    ('Singapore', 'SG'),
    ('Saint Helena, Ascension and Tristan da Cunha', 'SH'),
    ('Slovenia', 'SI'),
    ('Svalbard and Jan Mayen', 'SJ'),
    ('Slovakia', 'SK'),
    ('Sierra Leone', 'SL'),
    ('San Marino', 'SM'),
    ('Senegal', 'SN'),
    ('Somalia', 'SO'),
    ('Suriname', 'SR'),
    ('South Sudan', 'SS'),
    ('São Tomé and Príncipe', 'ST'),
    ('El Salvador', 'SV'),
    ('Sint Maarten (Dutch part)', 'SX'),
    ('Syria', 'SY'),
    ('Eswatini', 'SZ'),
    ('Turks and Caicos Islands', 'TC'),
    ('Chad', 'TD'),
    ('French Southern Territories', 'TF'),
    ('Togo', 'TG'),
    ('Thailand', 'TH'),
    ('Tajikistan', 'TJ'),
    ('Tokelau', 'TK'),
    ('Timor-Leste', 'TL'),
    ('Turkmenistan', 'TM'),
    ('Tunisia', 'TN'),
    ('Tonga', 'TO'),
    ('Türkiye', 'TR'),
    ('Trinidad and Tobago', 'TT'),
    ('Tuvalu', 'TV'),
    ('Taiwan', 'TW'),
    ('Tanzania', 'TZ'),
    ('Ukraine', 'UA'),
    ('Uganda', 'UG'),
    ('USA Minor Outlying Islands', 'UM'),
    ('United States', 'US'),
    ('Uruguay', 'UY'),
    ('Uzbekistan', 'UZ'),
    ('Holy See (Vatican City State)', 'VA'),
    ('Saint Vincent and the Grenadines', 'VC'),
    ('Venezuela', 'VE'),
    ('Virgin Islands (British)', 'VG'),
    ('Virgin Islands (USA)', 'VI'),
    ('Vietnam', 'VN'),
    ('Vanuatu', 'VU'),
    ('Wallis and Futuna', 'WF'),
    ('Samoa', 'WS'),
    ('Kosovo', 'XK'),
    ('Yemen', 'YE'),
    ('Mayotte', 'YT'),
    ('South Africa', 'ZA'),
    ('Zambia', 'ZM'),
    ('Zimbabwe', 'ZW')
ON CONFLICT (code) DO NOTHING;

-- res_country_state is created but deliberately NOT seeded. The reference
-- carries 1780 of them, nothing in godo reads states yet, and an empty table
-- is a working model; the rows can be loaded later without a schema change.

INSERT INTO utm_medium (name)
SELECT v.name FROM (VALUES
    ('Website'),
    ('Phone'),
    ('Direct'),
    ('Email'),
    ('Banner'),
    ('X'),
    ('Facebook'),
    ('LinkedIn'),
    ('Television'),
    ('Google Adwords')
) AS v(name)
WHERE NOT EXISTS (SELECT 1 FROM utm_medium m WHERE m.name = v.name);

INSERT INTO utm_source (name)
SELECT v.name FROM (VALUES
    ('Search engine'),
    ('Lead Recall'),
    ('Newsletter'),
    ('Facebook'),
    ('X'),
    ('LinkedIn'),
    ('Monster'),
    ('Glassdoor'),
    ('Craigslist')
) AS v(name)
WHERE NOT EXISTS (SELECT 1 FROM utm_source s WHERE s.name = v.name);

-- utm_campaign is created empty: the reference ships no campaigns either.

-- crm.lead's source_id/medium_id/campaign_id columns predate these tables and
-- were plain INTEGERs with a comment saying they "would reference utm.source if
-- exists". They exist now, so the constraints can be real.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'crm_lead' AND column_name = 'source_id')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_source_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_source_id_fkey
            FOREIGN KEY (source_id) REFERENCES utm_source(id) ON DELETE SET NULL;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'crm_lead' AND column_name = 'medium_id')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_medium_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_medium_id_fkey
            FOREIGN KEY (medium_id) REFERENCES utm_medium(id) ON DELETE SET NULL;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'crm_lead' AND column_name = 'campaign_id')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_campaign_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_campaign_id_fkey
            FOREIGN KEY (campaign_id) REFERENCES utm_campaign(id) ON DELETE SET NULL;
    END IF;
END $$;
