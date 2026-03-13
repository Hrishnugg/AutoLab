CREATE TABLE scout_findings (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  scout_key TEXT NOT NULL,
  scout_label TEXT NOT NULL,
  recommendation TEXT NOT NULL CHECK (recommendation IN ('hydrate', 'propose', 'watch', 'archive')),
  relevance_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  novelty_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  urgency_score NUMERIC(5,2) NOT NULL DEFAULT 0,
  confidence NUMERIC(5,2) NOT NULL DEFAULT 0,
  rationale TEXT NOT NULL DEFAULT '',
  signals JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (research_item_id, scout_key)
);

CREATE INDEX idx_scout_findings_research_item_id
  ON scout_findings (research_item_id, updated_at DESC);

CREATE INDEX idx_scout_findings_recommendation
  ON scout_findings (recommendation, updated_at DESC);

CREATE TRIGGER trg_scout_findings_updated_at
BEFORE UPDATE ON scout_findings
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

