DROP INDEX IF EXISTS idx_portfolio_policies_created_at;
DROP INDEX IF EXISTS idx_portfolio_policies_single_active;
DROP TRIGGER IF EXISTS trg_portfolio_policies_updated_at ON portfolio_policies;
DROP TABLE IF EXISTS portfolio_policies;

DROP INDEX IF EXISTS idx_thread_allocations_dispatch_priority;
DROP TRIGGER IF EXISTS trg_thread_allocations_updated_at ON thread_allocations;
DROP TABLE IF EXISTS thread_allocations;

DROP INDEX IF EXISTS idx_strategic_council_votes_session_round;
DROP INDEX IF EXISTS idx_strategic_council_votes_unique;
DROP TRIGGER IF EXISTS trg_strategic_council_votes_updated_at ON strategic_council_votes;
DROP TABLE IF EXISTS strategic_council_votes;

DROP INDEX IF EXISTS idx_strategic_council_sessions_scope_created_at;
DROP INDEX IF EXISTS idx_strategic_council_sessions_status_created_at;
DROP TRIGGER IF EXISTS trg_strategic_council_sessions_updated_at ON strategic_council_sessions;
DROP TABLE IF EXISTS strategic_council_sessions;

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
