DROP VIEW IF EXISTS effective_thread_allocations;

DROP INDEX IF EXISTS idx_experiment_runs_failure_class_updated_at;
DROP INDEX IF EXISTS idx_workflow_runs_failure_class_created_at;

DROP TRIGGER IF EXISTS trg_thread_allocation_overrides_updated_at ON thread_allocation_overrides;
DROP TABLE IF EXISTS thread_allocation_overrides;

ALTER TABLE experiment_runs
  DROP COLUMN IF EXISTS recommended_operator_action,
  DROP COLUMN IF EXISTS retryable,
  DROP COLUMN IF EXISTS failure_stage,
  DROP COLUMN IF EXISTS failure_class;

ALTER TABLE workflow_runs
  DROP COLUMN IF EXISTS recommended_operator_action,
  DROP COLUMN IF EXISTS retryable,
  DROP COLUMN IF EXISTS failure_stage,
  DROP COLUMN IF EXISTS failure_class;
