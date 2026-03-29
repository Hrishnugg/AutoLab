DROP INDEX IF EXISTS idx_scout_evidence_source_shard;
DROP INDEX IF EXISTS idx_scout_evidence_task_created_at;
DROP INDEX IF EXISTS idx_scout_evidence_item_created_at;
DROP TRIGGER IF EXISTS trg_scout_evidence_updated_at ON scout_evidence;
DROP TABLE IF EXISTS scout_evidence;

DROP INDEX IF EXISTS idx_discovery_tasks_direction_key;
DROP INDEX IF EXISTS idx_discovery_tasks_target;
DROP INDEX IF EXISTS idx_discovery_tasks_batch_priority;
DROP TRIGGER IF EXISTS trg_discovery_tasks_updated_at ON discovery_tasks;
DROP TABLE IF EXISTS discovery_tasks;

DROP INDEX IF EXISTS idx_discovery_batches_status_created_at;
DROP TRIGGER IF EXISTS trg_discovery_batches_updated_at ON discovery_batches;
DROP TABLE IF EXISTS discovery_batches;

DROP INDEX IF EXISTS idx_workflow_runs_kind_status_scheduled_for;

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

ALTER TABLE workflow_runs
  DROP COLUMN IF EXISTS scheduled_for;
