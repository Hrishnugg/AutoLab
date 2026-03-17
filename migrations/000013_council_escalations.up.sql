ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN ('draft', 'under_review', 'council_required', 'approved', 'rejected', 'scheduled', 'superseded', 'cancelled'));

CREATE TABLE council_escalations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  proposal_id UUID NOT NULL REFERENCES proposals(id) ON DELETE CASCADE,
  route TEXT NOT NULL CHECK (route IN ('council_lite')),
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'resolved', 'dismissed')),
  reasons JSONB NOT NULL DEFAULT '[]'::jsonb,
  summary TEXT NOT NULL DEFAULT '',
  evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (proposal_id, status)
);

CREATE INDEX idx_council_escalations_updated_at
  ON council_escalations (updated_at DESC, created_at DESC);

CREATE TRIGGER trg_council_escalations_updated_at
BEFORE UPDATE ON council_escalations
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
