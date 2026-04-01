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

ALTER TABLE taste_metric_snapshots DROP CONSTRAINT IF EXISTS taste_metric_snapshots_metric_kind_check;

ALTER TABLE taste_metric_snapshots
  ADD CONSTRAINT taste_metric_snapshots_metric_kind_check
  CHECK (metric_kind IN ('backtest', 'convergence', 'internal_consistency', 'rollup', 'portfolio'));

CREATE TABLE taste_comparison_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL,
  baseline_version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  candidate_version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  source TEXT NOT NULL DEFAULT 'openalex',
  topic_shards JSONB NOT NULL DEFAULT '[]'::jsonb,
  from_date DATE,
  to_date DATE,
  sample_limit INT NOT NULL DEFAULT 200,
  cohort_hash TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
  summary_metrics JSONB NOT NULL DEFAULT '{}'::jsonb,
  report_markdown_uri TEXT NOT NULL DEFAULT '',
  report_json_uri TEXT NOT NULL DEFAULT '',
  winner_version_id UUID REFERENCES taste_score_versions(id) ON DELETE SET NULL,
  error TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  finished_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_taste_comparison_runs_workflow_run_id
  ON taste_comparison_runs (workflow_run_id)
  WHERE workflow_run_id IS NOT NULL;

CREATE INDEX idx_taste_comparison_runs_versions_created_at
  ON taste_comparison_runs (candidate_version_id, baseline_version_id, created_at DESC);

CREATE TABLE taste_comparison_examples (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  comparison_run_id UUID NOT NULL REFERENCES taste_comparison_runs(id) ON DELETE CASCADE,
  source TEXT NOT NULL,
  external_id TEXT NOT NULL,
  canonical_key TEXT NOT NULL DEFAULT '',
  canonical_url TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  topic_shard TEXT NOT NULL DEFAULT '',
  published_at TIMESTAMPTZ,
  input_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
  outcome_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
  baseline_predicted_scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  baseline_predicted_direction JSONB NOT NULL DEFAULT '{}'::jsonb,
  candidate_predicted_scores JSONB NOT NULL DEFAULT '{}'::jsonb,
  candidate_predicted_direction JSONB NOT NULL DEFAULT '{}'::jsonb,
  score_delta NUMERIC(6,3) NOT NULL DEFAULT 0,
  confidence_delta NUMERIC(6,3) NOT NULL DEFAULT 0,
  baseline_top_decile BOOLEAN NOT NULL DEFAULT FALSE,
  candidate_top_decile BOOLEAN NOT NULL DEFAULT FALSE,
  actual_top_decile BOOLEAN NOT NULL DEFAULT FALSE,
  winner_version_id UUID REFERENCES taste_score_versions(id) ON DELETE SET NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (comparison_run_id, source, external_id)
);

CREATE INDEX idx_taste_comparison_examples_run_score_delta
  ON taste_comparison_examples (comparison_run_id, score_delta DESC, created_at ASC);

CREATE TABLE taste_outcome_signals (
  research_item_id UUID PRIMARY KEY REFERENCES research_items(id) ON DELETE CASCADE,
  citation_count INT NOT NULL DEFAULT 0,
  influence_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  derivative_repo_count INT NOT NULL DEFAULT 0,
  derivative_model_count INT NOT NULL DEFAULT 0,
  downstream_adoption_count INT NOT NULL DEFAULT 0,
  adoption_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  overall_outcome_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
  refreshed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_taste_outcome_signals_updated_at
BEFORE UPDATE ON taste_outcome_signals
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_taste_outcome_signals_refreshed_at
  ON taste_outcome_signals (refreshed_at DESC);

CREATE INDEX idx_taste_outcome_signals_overall_score
  ON taste_outcome_signals (overall_outcome_score DESC, refreshed_at DESC);

CREATE TABLE taste_thread_rollups (
  thread_id UUID PRIMARY KEY REFERENCES research_threads(id) ON DELETE CASCADE,
  version_id UUID NOT NULL REFERENCES taste_score_versions(id) ON DELETE RESTRICT,
  comparison_run_id UUID REFERENCES taste_comparison_runs(id) ON DELETE SET NULL,
  quality_score NUMERIC(6,3) NOT NULL DEFAULT 0,
  calibration_confidence NUMERIC(6,3) NOT NULL DEFAULT 0,
  outcome_momentum NUMERIC(6,3) NOT NULL DEFAULT 0,
  evidence_breadth NUMERIC(6,3) NOT NULL DEFAULT 0,
  allocation_hint JSONB NOT NULL DEFAULT '{}'::jsonb,
  payload JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_taste_thread_rollups_updated_at
BEFORE UPDATE ON taste_thread_rollups
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE INDEX idx_taste_thread_rollups_version_quality
  ON taste_thread_rollups (version_id, quality_score DESC, updated_at DESC);
