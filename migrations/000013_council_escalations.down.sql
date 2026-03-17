DROP TRIGGER IF EXISTS trg_council_escalations_updated_at ON council_escalations;
DROP INDEX IF EXISTS idx_council_escalations_updated_at;
DROP TABLE IF EXISTS council_escalations;

ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN ('draft', 'under_review', 'approved', 'rejected', 'scheduled', 'superseded', 'cancelled'));
