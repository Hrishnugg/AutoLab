CREATE TABLE IF NOT EXISTS engineer_iterations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  session_id UUID NOT NULL REFERENCES engineer_sessions(id) ON DELETE CASCADE,
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  iteration_number INT NOT NULL CHECK (iteration_number >= 1),
  status TEXT NOT NULL DEFAULT 'authoring'
    CHECK (status IN ('authoring', 'ready_for_review', 'reviewed', 'resumed', 'terminal')),
  mode TEXT NOT NULL DEFAULT 'plan' CHECK (mode IN ('plan', 'build')),
  ready_git_sha TEXT,
  ready_git_tag TEXT,
  scratchpad TEXT NOT NULL DEFAULT '',
  critic_verdict TEXT NOT NULL DEFAULT '',
  tokens_in BIGINT NOT NULL DEFAULT 0,
  tokens_out BIGINT NOT NULL DEFAULT 0,
  cost_cents BIGINT NOT NULL DEFAULT 0,
  turn_count INT NOT NULL DEFAULT 0,
  tool_call_count INT NOT NULL DEFAULT 0,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ready_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (session_id, iteration_number)
);

CREATE TRIGGER trg_engineer_iterations_updated_at
BEFORE UPDATE ON engineer_iterations
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_engineer_iterations_session_number
  ON engineer_iterations (session_id, iteration_number DESC);

CREATE INDEX IF NOT EXISTS idx_engineer_iterations_status_created_at
  ON engineer_iterations (status, created_at DESC);
