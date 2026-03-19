ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_route_check;
ALTER TABLE council_escalations DROP CONSTRAINT IF EXISTS council_escalations_status_check;

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_route_check
  CHECK (route IN ('council_lite', 'council'));

ALTER TABLE council_escalations
  ADD CONSTRAINT council_escalations_status_check
  CHECK (status IN ('pending', 'under_review', 'resolved', 'dismissed'));

CREATE TABLE council_votes (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  escalation_id UUID NOT NULL REFERENCES council_escalations(id) ON DELETE CASCADE,
  proposal_id UUID NOT NULL REFERENCES proposals(id) ON DELETE CASCADE,
  council_role TEXT NOT NULL,
  model_provider TEXT NOT NULL,
  model_name TEXT NOT NULL,
  recommendation TEXT NOT NULL CHECK (recommendation IN ('approve', 'revise', 'reject', 'veto')),
  confidence NUMERIC(5,2) NOT NULL DEFAULT 0,
  summary TEXT NOT NULL DEFAULT '',
  reasoning JSONB NOT NULL DEFAULT '{}'::jsonb,
  scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (escalation_id, council_role, model_provider, model_name)
);

CREATE INDEX idx_council_votes_escalation_created_at
  ON council_votes (escalation_id, created_at DESC);

CREATE INDEX idx_council_votes_proposal_created_at
  ON council_votes (proposal_id, created_at DESC);

CREATE TRIGGER trg_council_votes_updated_at
BEFORE UPDATE ON council_votes
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
