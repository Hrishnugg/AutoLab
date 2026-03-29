DROP TABLE IF EXISTS taste_metric_snapshots;
DROP TABLE IF EXISTS taste_internal_consistency_events;
DROP TABLE IF EXISTS taste_convergence_events;
DROP TABLE IF EXISTS taste_backtest_examples;
DROP TABLE IF EXISTS taste_backtest_runs;

ALTER TABLE taste_score_versions
  DROP COLUMN IF EXISTS scoring_config;

ALTER TABLE workflow_runs DROP CONSTRAINT IF EXISTS workflow_runs_workflow_kind_check;

ALTER TABLE workflow_runs
  ADD CONSTRAINT workflow_runs_workflow_kind_check
  CHECK (workflow_kind IN (
    'ingest',
    'discovery_sync',
    'web_discovery',
    'scout',
    'architect',
    'review',
    'council',
    'engineer_dispatch',
    'engineer_sync',
    'chronicler',
    'manifest_rebuild',
    'manifest_refresh',
    'taste_backtest'
  ));
