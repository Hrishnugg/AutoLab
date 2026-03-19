DROP TRIGGER IF EXISTS trg_council_votes_updated_at ON council_votes;
DROP INDEX IF EXISTS idx_council_votes_proposal_created_at;
DROP INDEX IF EXISTS idx_council_votes_escalation_created_at;
DROP TABLE IF EXISTS council_votes;

ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_status_check;
ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_route_check;

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_route_check
  CHECK (route IN ('council_lite'));

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_status_check
  CHECK (status IN ('pending', 'resolved', 'dismissed'));
