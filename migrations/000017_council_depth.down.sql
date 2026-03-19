ALTER TABLE council_votes DROP CONSTRAINT IF EXISTS council_votes_escalation_round_seat_provider_model_key;

ALTER TABLE council_votes
  ADD CONSTRAINT council_votes_escalation_id_council_role_model_provider_model_name_key
  UNIQUE (escalation_id, council_role, model_provider, model_name);

ALTER TABLE council_votes
  DROP COLUMN IF EXISTS round;

ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_final_recommendation_check;
ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_status_check;

ALTER TABLE council_escalations
  DROP COLUMN IF EXISTS current_round,
  DROP COLUMN IF EXISTS final_recommendation,
  DROP COLUMN IF EXISTS resolved_by;

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_status_check
  CHECK (status IN ('pending', 'under_review', 'resolved', 'dismissed'));

DROP INDEX IF EXISTS idx_proposals_active_source_unique;

CREATE UNIQUE INDEX idx_proposals_active_source_unique
  ON proposals (source_research_item_id)
  WHERE source_research_item_id IS NOT NULL
    AND status IN ('draft', 'under_review', 'approved', 'scheduled');

ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN ('draft', 'under_review', 'council_required', 'approved', 'rejected', 'scheduled', 'superseded', 'cancelled'));
