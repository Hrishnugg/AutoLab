ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN ('draft', 'under_review', 'council_required', 'human_gate_required', 'approved', 'rejected', 'scheduled', 'superseded', 'cancelled'));

DROP INDEX IF EXISTS idx_proposals_active_source_unique;

CREATE UNIQUE INDEX idx_proposals_active_source_unique
  ON proposals (source_research_item_id)
  WHERE source_research_item_id IS NOT NULL
    AND status IN ('draft', 'under_review', 'council_required', 'human_gate_required', 'approved', 'scheduled');

ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_status_check;
ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_final_recommendation_check;

ALTER TABLE council_escalations
  ADD COLUMN IF NOT EXISTS current_round INT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS final_recommendation TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS resolved_by TEXT NOT NULL DEFAULT '';

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_status_check
  CHECK (status IN ('pending', 'under_review', 'human_gate_required', 'blocked_configuration', 'resolved', 'dismissed'));

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_final_recommendation_check
  CHECK (final_recommendation IN ('', 'approve', 'revise', 'reject', 'veto'));

ALTER TABLE council_votes
  ADD COLUMN IF NOT EXISTS round INT NOT NULL DEFAULT 1;

ALTER TABLE council_votes DROP CONSTRAINT IF EXISTS council_votes_escalation_id_council_role_model_provider_model_name_key;
ALTER TABLE council_votes DROP CONSTRAINT IF EXISTS council_votes_escalation_id_council_role_model_provider_mod_key;
ALTER TABLE council_votes DROP CONSTRAINT IF EXISTS council_votes_escalation_round_seat_provider_model_key;

ALTER TABLE council_votes
  ADD CONSTRAINT council_votes_escalation_round_seat_provider_model_key
  UNIQUE (escalation_id, round, council_role, model_provider, model_name);
