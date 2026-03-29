ALTER TABLE workflow_runs
  ADD COLUMN IF NOT EXISTS scheduled_for TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'scout',
    'architect',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'discovery_sync',
    'web_discovery',
    'taste_backtest',
    'taste_convergence',
    'taste_internal_consistency',
    'scout_source_scan',
    'scout_corroborate',
    'scout_hydrate',
    'scout_merge'
  ));

CREATE INDEX IF NOT EXISTS idx_workflow_runs_kind_status_scheduled_for
  ON workflow_runs (workflow_kind, status, scheduled_for, created_at);

CREATE TABLE discovery_batches (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  trigger_kind TEXT NOT NULL CHECK (trigger_kind IN ('manual', 'background', 'watch_revisit')),
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'partial', 'failed', 'cancelled')),
  root_filters JSONB NOT NULL DEFAULT '{}'::jsonb,
  summary JSONB NOT NULL DEFAULT '{}'::jsonb,
  latest_error TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at TIMESTAMPTZ
);

CREATE TRIGGER trg_discovery_batches_updated_at
BEFORE UPDATE ON discovery_batches
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_discovery_batches_status_created_at
  ON discovery_batches (status, created_at DESC);

CREATE TABLE discovery_tasks (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  batch_id UUID NOT NULL REFERENCES discovery_batches(id) ON DELETE CASCADE,
  parent_task_id UUID REFERENCES discovery_tasks(id) ON DELETE CASCADE,
  task_kind TEXT NOT NULL CHECK (task_kind IN ('source_scan', 'corroborate', 'hydrate_paper', 'merge_candidate')),
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'partial', 'failed', 'cancelled')),
  priority INT NOT NULL DEFAULT 100,
  source TEXT NOT NULL DEFAULT '',
  topic_shard TEXT NOT NULL DEFAULT '',
  query TEXT NOT NULL DEFAULT '',
  target_kind TEXT NOT NULL DEFAULT '',
  target_id UUID,
  direction_key TEXT NOT NULL DEFAULT '',
  scheduled_for TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  attempt INT NOT NULL DEFAULT 0,
  input_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  result_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  error TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ
);

CREATE TRIGGER trg_discovery_tasks_updated_at
BEFORE UPDATE ON discovery_tasks
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_discovery_tasks_batch_priority
  ON discovery_tasks (batch_id, status, priority, scheduled_for, created_at);

CREATE INDEX idx_discovery_tasks_target
  ON discovery_tasks (target_kind, target_id, task_kind, created_at DESC);

CREATE INDEX idx_discovery_tasks_direction_key
  ON discovery_tasks (direction_key, topic_shard, scheduled_for DESC);

CREATE TABLE scout_evidence (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  observation_id UUID REFERENCES research_item_observations(id) ON DELETE SET NULL,
  discovery_task_id UUID NOT NULL REFERENCES discovery_tasks(id) ON DELETE CASCADE,
  source TEXT NOT NULL DEFAULT '',
  topic_shard TEXT NOT NULL DEFAULT '',
  scout_key TEXT NOT NULL,
  scout_label TEXT NOT NULL DEFAULT '',
  recommendation TEXT NOT NULL DEFAULT '',
  relevance_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  novelty_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  urgency_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  bridging_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  tractability_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  impact_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  community_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  strategic_fit_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  final_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  confidence NUMERIC(6,3) NOT NULL DEFAULT 0,
  rationale TEXT NOT NULL DEFAULT '',
  signals JSONB NOT NULL DEFAULT '{}'::jsonb,
  explanation JSONB NOT NULL DEFAULT '{}'::jsonb,
  model_provider TEXT NOT NULL DEFAULT '',
  model_name TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_scout_evidence_updated_at
BEFORE UPDATE ON scout_evidence
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_scout_evidence_item_created_at
  ON scout_evidence (research_item_id, created_at DESC);

CREATE INDEX idx_scout_evidence_task_created_at
  ON scout_evidence (discovery_task_id, created_at DESC);

CREATE INDEX idx_scout_evidence_source_shard
  ON scout_evidence (source, topic_shard, created_at DESC);
