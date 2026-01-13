-- Cooperative Module - Rollback Migration

-- Drop triggers first
DROP TRIGGER IF EXISTS trigger_coop_member_membership_number ON coop_member;
DROP TRIGGER IF EXISTS trigger_coop_document_updated_at ON coop_document;
DROP TRIGGER IF EXISTS trigger_coop_election_updated_at ON coop_election;
DROP TRIGGER IF EXISTS trigger_coop_resolution_updated_at ON coop_resolution;
DROP TRIGGER IF EXISTS trigger_coop_meeting_updated_at ON coop_meeting;
DROP TRIGGER IF EXISTS trigger_coop_position_updated_at ON coop_position;
DROP TRIGGER IF EXISTS trigger_coop_member_updated_at ON coop_member;
DROP TRIGGER IF EXISTS trigger_coop_cooperative_updated_at ON coop_cooperative;

-- Drop function
DROP FUNCTION IF EXISTS generate_membership_number();

-- Drop sequence
DROP SEQUENCE IF EXISTS coop_membership_number_seq;

-- Drop junction tables
DROP TABLE IF EXISTS coop_election_coop_member_candidate_ids_rel CASCADE;
DROP TABLE IF EXISTS coop_meeting_coop_member_attendee_ids_rel CASCADE;

-- Drop main tables in reverse dependency order
DROP TABLE IF EXISTS coop_document CASCADE;
DROP TABLE IF EXISTS coop_election CASCADE;
DROP TABLE IF EXISTS coop_resolution CASCADE;
DROP TABLE IF EXISTS coop_meeting CASCADE;
DROP TABLE IF EXISTS coop_position CASCADE;
DROP TABLE IF EXISTS coop_member CASCADE;
DROP TABLE IF EXISTS coop_cooperative CASCADE;
