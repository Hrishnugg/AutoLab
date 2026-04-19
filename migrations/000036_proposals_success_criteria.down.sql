DROP INDEX IF EXISTS idx_proposals_success_criteria_present;

ALTER TABLE proposals
  DROP COLUMN IF EXISTS success_criteria_json;
