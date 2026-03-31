CREATE UNIQUE INDEX idx_experiments_proposal_unique
  ON experiments (proposal_id);

ALTER TABLE experiments DROP CONSTRAINT IF EXISTS experiments_backlog_item_id_fkey;
ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_backlog_item_id_fkey;

DROP INDEX IF EXISTS idx_experiments_backlog_item_id;
DROP INDEX IF EXISTS idx_experiments_parent_experiment_id;
DROP INDEX IF EXISTS idx_proposals_backlog_item_id;
DROP INDEX IF EXISTS idx_proposals_supersedes_proposal_id;
DROP INDEX IF EXISTS idx_proposals_parent_proposal_id;
DROP INDEX IF EXISTS idx_thread_backlog_items_plan_priority;
DROP INDEX IF EXISTS idx_thread_backlog_items_thread_status_priority;
DROP TRIGGER IF EXISTS trg_thread_backlog_items_updated_at ON thread_backlog_items;
DROP TABLE IF EXISTS thread_backlog_items;

ALTER TABLE reports
  DROP COLUMN IF EXISTS recommended_next_steps;

ALTER TABLE experiments
  DROP COLUMN IF EXISTS experiment_kind,
  DROP COLUMN IF EXISTS parent_experiment_id,
  DROP COLUMN IF EXISTS backlog_item_id;

ALTER TABLE proposals
  DROP COLUMN IF EXISTS revision_reason,
  DROP COLUMN IF EXISTS revision_number,
  DROP COLUMN IF EXISTS backlog_item_id,
  DROP COLUMN IF EXISTS supersedes_proposal_id,
  DROP COLUMN IF EXISTS parent_proposal_id;

DROP INDEX IF EXISTS idx_thread_program_plans_thread_created_at;
DROP INDEX IF EXISTS idx_thread_program_plans_single_active;
DROP TRIGGER IF EXISTS trg_thread_program_plans_updated_at ON thread_program_plans;
DROP TABLE IF EXISTS thread_program_plans;

ALTER TABLE proposals DROP CONSTRAINT IF EXISTS proposals_status_check;

ALTER TABLE proposals
  ADD CONSTRAINT proposals_status_check
  CHECK (status IN (
    'draft',
    'under_review',
    'council_required',
    'human_gate_required',
    'approved',
    'rejected',
    'scheduled',
    'superseded',
    'cancelled'
  ));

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
    'scout_merge',
    'strategic_council'
  ));
