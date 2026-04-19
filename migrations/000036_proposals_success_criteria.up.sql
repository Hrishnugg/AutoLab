ALTER TABLE proposals
  ADD COLUMN IF NOT EXISTS success_criteria_json JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE INDEX IF NOT EXISTS idx_proposals_success_criteria_present
  ON proposals (id)
  WHERE success_criteria_json IS NOT NULL
    AND success_criteria_json <> '{}'::jsonb;
