CREATE TABLE IF NOT EXISTS critic_reviews (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  iteration_id UUID NOT NULL REFERENCES engineer_iterations(id) ON DELETE CASCADE,
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  reviewed_git_sha TEXT NOT NULL,
  review_stage TEXT NOT NULL DEFAULT 'pre_launch'
    CHECK (review_stage IN ('pre_launch', 'post_run')),
  verdict TEXT NOT NULL
    CHECK (verdict IN ('launch_full', 'revise', 'block', 'escalate_to_architect', 'conclusive')),
  feedback_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  confidence NUMERIC(5,4) NOT NULL DEFAULT 0
    CHECK (confidence >= 0 AND confidence <= 1),
  flagged_issues JSONB NOT NULL DEFAULT '[]'::jsonb,
  llm_run_id UUID REFERENCES llm_runs(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_critic_reviews_iteration_created_at
  ON critic_reviews (iteration_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_critic_reviews_verdict_created_at
  ON critic_reviews (verdict, created_at DESC);
