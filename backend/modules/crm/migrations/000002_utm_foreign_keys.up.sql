-- crm_lead.source_id/medium_id/campaign_id were created as plain INTEGERs with
-- a comment saying they "would reference utm.source if exists". The utm tables
-- are created by core migration 000037, which runs before any module installs,
-- so on a fresh database crm_lead does not exist yet when that migration adds
-- its guarded constraints and they are skipped. This adds them at crm install
-- time, when both sides are present. Both places are guarded, so whichever runs
-- second does nothing.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'utm_source')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_source_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_source_id_fkey
            FOREIGN KEY (source_id) REFERENCES utm_source(id) ON DELETE SET NULL;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'utm_medium')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_medium_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_medium_id_fkey
            FOREIGN KEY (medium_id) REFERENCES utm_medium(id) ON DELETE SET NULL;
    END IF;

    IF EXISTS (SELECT 1 FROM information_schema.tables
               WHERE table_schema = 'public' AND table_name = 'utm_campaign')
       AND NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'crm_lead_campaign_id_fkey') THEN
        ALTER TABLE crm_lead ADD CONSTRAINT crm_lead_campaign_id_fkey
            FOREIGN KEY (campaign_id) REFERENCES utm_campaign(id) ON DELETE SET NULL;
    END IF;
END $$;
