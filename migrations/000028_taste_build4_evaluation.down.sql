DROP INDEX IF EXISTS idx_taste_thread_rollups_version_quality;
DROP TRIGGER IF EXISTS trg_taste_thread_rollups_updated_at ON taste_thread_rollups;
DROP TABLE IF EXISTS taste_thread_rollups;

DROP INDEX IF EXISTS idx_taste_outcome_signals_overall_score;
DROP INDEX IF EXISTS idx_taste_outcome_signals_refreshed_at;
DROP TRIGGER IF EXISTS trg_taste_outcome_signals_updated_at ON taste_outcome_signals;
DROP TABLE IF EXISTS taste_outcome_signals;

DROP INDEX IF EXISTS idx_taste_comparison_examples_run_score_delta;
DROP TABLE IF EXISTS taste_comparison_examples;

DROP INDEX IF EXISTS idx_taste_comparison_runs_versions_created_at;
DROP INDEX IF EXISTS idx_taste_comparison_runs_workflow_run_id;
DROP TABLE IF EXISTS taste_comparison_runs;

ALTER TABLE taste_metric_snapshots DROP CONSTRAINT IF EXISTS taste_metric_snapshots_metric_kind_check;

ALTER TABLE taste_metric_snapshots
  ADD CONSTRAINT taste_metric_snapshots_metric_kind_check
  CHECK (metric_kind IN ('backtest', 'convergence', 'internal_consistency', 'rollup'));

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
    'scout_source_scan',
    'scout_corroborate',
    'scout_hydrate',
    'scout_merge',
    'strategic_council'
  ));
