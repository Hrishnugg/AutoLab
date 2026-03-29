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
    'taste_internal_consistency'
  ));

ALTER TABLE taste_score_versions
  ADD COLUMN IF NOT EXISTS scoring_config JSONB NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE taste_backtest_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  source TEXT NOT NULL DEFAULT 'openalex',
  topic_shards JSONB NOT NULL DEFAULT '[]'::jsonb,
  from_date DATE,
  to_date DATE,
  sample_limit INT NOT NULL DEFAULT 200,
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
  summary_metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
  report_markdown_uri TEXT NOT NULL DEFAULT '',
  report_json_uri TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_taste_backtest_runs_workflow_run_id
  ON taste_backtest_runs (workflow_run_id)
  WHERE workflow_run_id IS NOT NULL;

CREATE TABLE taste_backtest_examples (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  backtest_run_id UUID NOT NULL REFERENCES taste_backtest_runs(id) ON DELETE CASCADE,
  source TEXT NOT NULL,
  external_id TEXT NOT NULL,
  canonical_key TEXT NOT NULL DEFAULT '',
  canonical_url TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  topic_shard TEXT NOT NULL DEFAULT '',
  published_at TIMESTAMPTZ,
  input_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
  predicted_scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  predicted_direction JSONB NOT NULL DEFAULT '{}'::jsonb,
  outcome_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
  outcome_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  label TEXT NOT NULL DEFAULT '' CHECK (label IN ('hit', 'miss', 'insufficient_outcome_data')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (backtest_run_id, source, external_id)
);

CREATE TABLE taste_convergence_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  direction_key TEXT NOT NULL DEFAULT '',
  lag_days INT NOT NULL DEFAULT 0,
  signal_strength NUMERIC(6,3) NOT NULL DEFAULT 0,
  matched_research_item_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
  evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_taste_convergence_events_item_version_direction
  ON taste_convergence_events (research_item_id, version_id, direction_key);

CREATE TABLE taste_internal_consistency_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  research_item_id UUID NOT NULL REFERENCES research_items(id) ON DELETE CASCADE,
  proposal_id UUID REFERENCES proposals(id) ON DELETE SET NULL,
  experiment_id UUID REFERENCES experiments(id) ON DELETE SET NULL,
  report_id UUID REFERENCES reports(id) ON DELETE SET NULL,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  outcome_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  label TEXT NOT NULL DEFAULT '' CHECK (label IN ('hit', 'miss', 'insufficient_outcome_data')),
  evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_taste_internal_consistency_report_version
  ON taste_internal_consistency_events (report_id, version_id)
  WHERE report_id IS NOT NULL;

CREATE TABLE taste_metric_snapshots (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  metric_kind TEXT NOT NULL CHECK (metric_kind IN ('backtest', 'convergence', 'internal_consistency', 'rollup')),
  window_label TEXT NOT NULL DEFAULT '',
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_taste_metric_snapshots_kind_created_at
  ON taste_metric_snapshots (metric_kind, created_at DESC);
