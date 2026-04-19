DROP INDEX IF EXISTS idx_engineer_sessions_status_created_at;
DROP TRIGGER IF EXISTS trg_engineer_sessions_updated_at ON engineer_sessions;
DROP TABLE IF EXISTS engineer_sessions;

ALTER TABLE prompt_versions DROP CONSTRAINT IF EXISTS prompt_versions_role_check;

ALTER TABLE prompt_versions
  ADD CONSTRAINT prompt_versions_role_check
  CHECK (role IN (
    'scout',
    'architect',
    'reviewer',
    'council',
    'strategic_council',
    'chronicler',
    'manifest'
  ));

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
