ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'architect_thread_plan',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'engineer_session',
    'engineer_iteration',
    'critic_review',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'discovery_sync',
    'web_discovery',
    'taste_backtest',
    'taste_convergence',
    'taste_internal_consistency',
    'taste_compare',
    'taste_outcome_backfill',
    'taste_rollup_refresh',
    'scout_source_scan',
    'scout_corroborate',
    'scout_hydrate',
    'scout_merge',
    'strategic_council'
  ));

ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;

ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN (
    'scout',
    'architect',
    'reviewer',
    'council',
    'strategic_council',
    'engineer',
    'critic',
    'chronicler',
    'manifest'
  ));

CREATE TABLE IF NOT EXISTS engineer_sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  experiment_id UUID NOT NULL UNIQUE REFERENCES experiments(id) ON DELETE CASCADE,
  opencode_version TEXT NOT NULL,
  opencode_session_id TEXT,
  status TEXT NOT NULL DEFAULT 'running'
    CHECK (status IN ('running', 'completed', 'blocked', 'budget_exceeded', 'timeout', 'killed')),
  terminal_reason TEXT NOT NULL DEFAULT '',
  iteration_count INT NOT NULL DEFAULT 0,
  total_tokens_in BIGINT NOT NULL DEFAULT 0,
  total_tokens_out BIGINT NOT NULL DEFAULT 0,
  total_cost_cents BIGINT NOT NULL DEFAULT 0,
  disk_bytes_peak BIGINT NOT NULL DEFAULT 0,
  metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ended_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_engineer_sessions_updated_at
BEFORE UPDATE ON engineer_sessions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX IF NOT EXISTS idx_engineer_sessions_status_created_at
  ON engineer_sessions (status, created_at DESC);
